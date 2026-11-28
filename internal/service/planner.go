package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"todo/internal/model"
	"todo/internal/storage"
)

const previewTTL = 15 * time.Minute

type PlannerRepo interface {
	LoadPlannerInputs(context.Context, int, model.Date) (storage.ScheduleInputs, error)
	LookupPlanConfirmation(context.Context, int, string, string) (model.Schedule, bool, error)
	ConfirmPlan(context.Context, int, storage.PlanCommit,
		func(storage.ScheduleInputs) ([]model.PlanPlacement, error),
		func(storage.ScheduleInputs) (model.Schedule, error)) (model.Schedule, error)
}

type Planner struct {
	repo        PlannerRepo
	defaultZone string
	now         func() time.Time
	key         [32]byte
}

func NewPlanner(repo PlannerRepo, loc *time.Location) *Planner {
	p := &Planner{repo: repo, defaultZone: loc.String(), now: time.Now}
	_, _ = rand.Read(p.key[:])
	return p
}

type proposedTask struct {
	ID    int   `json:"i"`
	Start int64 `json:"s"`
}

type previewToken struct {
	UserID    int            `json:"u"`
	Date      model.Date     `json:"d"`
	Mode      string         `json:"m"`
	Revision  string         `json:"r"`
	Generated int64          `json:"g"`
	Tasks     []proposedTask `json:"t"`
}

func (p *Planner) sign(token previewToken) (string, error) {
	raw, err := json.Marshal(token)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, p.key[:])
	mac.Write(raw)
	return base64.RawURLEncoding.EncodeToString(raw) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

func (p *Planner) parse(value string, userID int) (previewToken, error) {
	var token previewToken
	body, signature, ok := strings.Cut(value, ".")
	if !ok {
		return token, model.ErrPlanConflict
	}
	raw, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return token, model.ErrPlanConflict
	}
	sig, err := base64.RawURLEncoding.DecodeString(signature)
	if err != nil {
		return token, model.ErrPlanConflict
	}
	mac := hmac.New(sha256.New, p.key[:])
	mac.Write(raw)
	if base64.RawURLEncoding.EncodeToString(raw) != body || base64.RawURLEncoding.EncodeToString(sig) != signature ||
		!hmac.Equal(sig, mac.Sum(nil)) || json.Unmarshal(raw, &token) != nil || token.UserID != userID {
		return previewToken{}, model.ErrPlanConflict
	}
	return token, nil
}

func (p *Planner) settings(in storage.ScheduleInputs) storage.ScheduleInputs {
	if !in.SettingsFound {
		in.Settings = defaultPlanningSettings(p.defaultZone)
	}
	return in
}

func (p *Planner) Preview(ctx context.Context, userID int, date model.Date, mode string) (model.PlanPreview, error) {
	if mode != "full" && mode != "remaining" {
		return model.PlanPreview{}, fmt.Errorf("%w: mode must be full or remaining", model.ErrInvalidPlan)
	}
	in, err := p.repo.LoadPlannerInputs(ctx, userID, date)
	if err != nil {
		return model.PlanPreview{}, err
	}
	in = p.settings(in)
	now := p.now().UTC().Truncate(time.Second)
	env, err := makePlanContext(date, mode, now, in)
	if err != nil {
		return model.PlanPreview{}, err
	}
	if !now.Before(env.day.end) || (mode == "remaining" && now.Before(env.day.start)) {
		return model.PlanPreview{}, fmt.Errorf("%w: requested day is outside the planning mode", model.ErrInvalidPlan)
	}
	result, placements := offerPlan(env, in.Settings.PlanningPreferences, date, now)
	result.BaseRevision = env.snapshot.Revision
	result.ExpiresAt = minTime(now.Add(previewTTL), env.day.end)
	result.ID, err = p.sign(previewToken{UserID: userID, Date: date, Mode: mode, Revision: result.BaseRevision,
		Generated: now.Unix(), Tasks: placements})
	return result, err
}

func minTime(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

func digest(data []byte) string {
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

func (p *Planner) Confirm(ctx context.Context, userID int, key string, request model.PlanConfirmation) (model.Schedule, error) {
	if strings.TrimSpace(key) == "" || len(key) > 128 || request.PreviewID == "" ||
		request.BaseRevision == "" || request.Edits == nil {
		return model.Schedule{}, fmt.Errorf("%w: preview_id, base_revision, edits and Idempotency-Key are required", model.ErrInvalidPlan)
	}
	for _, edit := range request.Edits {
		if edit.TaskID <= 0 || (edit.Action != "place" && edit.Action != "exclude") ||
			(edit.Action == "place" && (edit.Start == nil || edit.Pinned == nil)) ||
			(edit.Action == "exclude" && (edit.Start != nil || edit.Pinned != nil)) {
			return model.Schedule{}, fmt.Errorf("%w: invalid edit", model.ErrInvalidPlan)
		}
	}

	body, err := json.Marshal(request)
	if err != nil {
		return model.Schedule{}, err
	}
	requestHash := digest(body)
	if saved, found, err := p.repo.LookupPlanConfirmation(ctx, userID, key, requestHash); err != nil || found {
		return saved, err
	}
	token, err := p.parse(request.PreviewID, userID)
	if err != nil || token.Revision != request.BaseRevision {
		return model.Schedule{}, model.ErrPlanConflict
	}
	return p.repo.ConfirmPlan(ctx, userID, storage.PlanCommit{
		Date: token.Date, Key: key, RequestHash: requestHash, PreviewHash: digest([]byte(request.PreviewID)),
	}, func(raw storage.ScheduleInputs) ([]model.PlanPlacement, error) {
		in := p.settings(raw)
		generated := time.Unix(token.Generated, 0).UTC()
		now := p.now().UTC()
		env, err := makePlanContext(token.Date, token.Mode, generated, in)
		if err != nil {
			return nil, err
		}
		if env.snapshot.Revision != token.Revision || !now.Before(minTime(generated.Add(previewTTL), env.day.end)) {
			return nil, model.ErrPlanConflict
		}
		return validatePlacements(env, in.Settings.PlanningPreferences, token, request.Edits, now)
	}, func(raw storage.ScheduleInputs) (model.Schedule, error) {
		return buildSchedule(token.Date, p.settings(raw))
	})
}

func (p *Planner) Review(ctx context.Context, userID int, date model.Date) (model.DayReview, error) {
	in, err := p.repo.LoadPlannerInputs(ctx, userID, date)
	if err != nil {
		return model.DayReview{}, err
	}
	loc, err := time.LoadLocation(p.settings(in).Settings.Zone)
	if err != nil {
		return model.DayReview{}, err
	}
	review := model.DayReview{Date: date, DoneIDs: []int{}, UnfinishedIDs: []int{}}
	for _, task := range in.Tasks {
		if task.DoneAt != nil && task.Done && model.DateOf(task.DoneAt.In(loc)) == date {
			review.DoneIDs = append(review.DoneIDs, task.ID)
		}
		if !task.Done && task.ScheduledFor != nil && *task.ScheduledFor == date {
			review.UnfinishedIDs = append(review.UnfinishedIDs, task.ID)
		}
	}
	return review, nil
}

package api

import (
	"context"
	"net/http"
	"net/url"
	"time"

	"github.com/vitaliipsl/crappy/internal/schedule"
)

type CreateScheduleRequest struct {
	Instruction string    `json:"instruction"`
	At          time.Time `json:"at"`
}

type SchedulesClient struct {
	*transport
}

func (c *SchedulesClient) Create(ctx context.Context, sessionID, instruction string, at time.Time) (schedule.Record, error) {
	var record schedule.Record

	err := c.session(ctx, sessionID, "POST", "/schedules", CreateScheduleRequest{Instruction: instruction, At: at}, &record)

	return record, err
}

func (c *SchedulesClient) Get(ctx context.Context, sessionID, id string) (schedule.Record, error) {
	var record schedule.Record

	err := c.session(ctx, sessionID, "GET", "/schedules/"+url.PathEscape(id), nil, &record)

	return record, err
}

func (c *SchedulesClient) List(ctx context.Context, sessionID string) ([]schedule.Record, error) {
	var records []schedule.Record

	err := c.session(ctx, sessionID, "GET", "/schedules", nil, &records)

	return records, err
}

func (c *SchedulesClient) Cancel(ctx context.Context, sessionID, id string) (schedule.Record, error) {
	var record schedule.Record

	err := c.session(ctx, sessionID, "POST", "/schedules/"+url.PathEscape(id)+"/cancel", nil, &record)

	return record, err
}

func (h *Handler) createSchedule(w http.ResponseWriter, r *http.Request) {
	var input CreateScheduleRequest
	if err := readRequest(w, r, &input); err != nil {
		writeError(w, err)

		return
	}

	record, err := h.services.Schedules.Create(r.Context(), r.PathValue("session"), input.Instruction, input.At)
	writeResponse(w, record, err)
}

func (h *Handler) getSchedule(w http.ResponseWriter, r *http.Request) {
	record, err := h.services.Schedules.Get(r.Context(), r.PathValue("session"), r.PathValue("schedule"))
	writeResponse(w, record, err)
}

func (h *Handler) listSchedules(w http.ResponseWriter, r *http.Request) {
	records, err := h.services.Schedules.List(r.Context(), r.PathValue("session"))
	writeResponse(w, records, err)
}

func (h *Handler) cancelSchedule(w http.ResponseWriter, r *http.Request) {
	record, err := h.services.Schedules.Cancel(r.Context(), r.PathValue("session"), r.PathValue("schedule"))
	writeResponse(w, record, err)
}

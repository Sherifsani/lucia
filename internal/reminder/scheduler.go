package reminder

import (
	"context"
	"log/slog"
	"time"

	"lucia/internal/config"
	"lucia/internal/group"
)

const birthdayShoutoutHour = 9

// Notifier delivers scheduled reminders, alarm nudges, and birthday shoutouts to WhatsApp.
type Notifier interface {
	NotifyReminder(ctx context.Context, r Reminder, nudgeNumber int) error
	NotifyBirthday(ctx context.Context, b group.Birthday) error
}

// Scheduler polls the reminder and birthday stores and dispatches due notifications.
type Scheduler struct {
	store      *Store
	groupStore *group.Store
	notifier   Notifier
	cfg        config.SchedulerConfig
	location   *time.Location
	logger     *slog.Logger
}

// NewScheduler creates a background Scheduler.
func NewScheduler(
	store *Store,
	groupStore *group.Store,
	notifier Notifier,
	cfg config.SchedulerConfig,
	location *time.Location,
	logger *slog.Logger,
) *Scheduler {
	return &Scheduler{
		store:      store,
		groupStore: groupStore,
		notifier:   notifier,
		cfg:        cfg,
		location:   location,
		logger:     logger,
	}
}

// Run blocks until ctx is cancelled, checking for due reminders and birthdays on every tick.
func (s *Scheduler) Run(ctx context.Context) {
	ticker := time.NewTicker(s.cfg.PollInterval)
	defer ticker.Stop()

	// Process immediately on startup so reminders missed during a restart fire right away.
	s.tick(ctx)

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.tick(ctx)
		}
	}
}

func (s *Scheduler) tick(ctx context.Context) {
	s.processDueReminders(ctx)
	s.processDueBirthdays(ctx)
}

func (s *Scheduler) processDueReminders(ctx context.Context) {
	now := time.Now().UTC()
	due, err := s.store.DueReminders(ctx, now)
	if err != nil {
		s.logger.Error("failed to query due reminders", "error", err)
		return
	}

	for _, item := range due {
		s.handleDueReminder(ctx, item, now)
	}
}

func (s *Scheduler) processDueBirthdays(ctx context.Context) {
	if s.groupStore == nil {
		return
	}
	localNow := time.Now().In(s.location)
	if localNow.Hour() < birthdayShoutoutHour {
		return
	}

	due, err := s.groupStore.DueBirthdays(ctx, int(localNow.Month()), localNow.Day(), localNow.Year())
	if err != nil {
		s.logger.Error("failed to query due birthdays", "error", err)
		return
	}

	for _, b := range due {
		if err := s.notifier.NotifyBirthday(ctx, b); err != nil {
			s.logger.Error("failed to deliver birthday shoutout", "person", b.PersonName, "chat", b.ChatJID, "error", err)
			continue
		}
		if err := s.groupStore.MarkBirthdayWished(ctx, b.ID, localNow.Year()); err != nil {
			s.logger.Error("failed to mark birthday wished", "id", b.ID, "error", err)
		}
	}
}

func (s *Scheduler) handleDueReminder(ctx context.Context, item Reminder, now time.Time) {
	nudgeNumber := item.NudgesSent + 1
	if err := s.notifier.NotifyReminder(ctx, item, nudgeNumber); err != nil {
		s.logger.Error("failed to deliver reminder", "id", item.ID, "chat", item.ChatJID, "error", err)
		return
	}

	if item.IsAlarm && nudgeNumber < s.cfg.AlarmMaxNudges {
		nextNudge := now.Add(s.cfg.AlarmNudgeEvery)
		if err := s.store.MarkNudging(ctx, item.ID, nudgeNumber, nextNudge); err != nil {
			s.logger.Error("failed to schedule alarm nudge", "id", item.ID, "error", err)
		}
		return
	}

	if nextTime, repeats := item.NextOccurrence(s.location); repeats {
		if err := s.store.Reschedule(ctx, item.ID, nextTime); err != nil {
			s.logger.Error("failed to reschedule recurring reminder", "id", item.ID, "error", err)
		}
		return
	}

	if err := s.store.MarkCompleted(ctx, item.ID); err != nil {
		s.logger.Error("failed to mark reminder completed", "id", item.ID, "error", err)
	}
}

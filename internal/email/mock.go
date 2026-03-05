package email

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"time"
)

var ErrEmailService = errors.New("email service unavailable")

type Service interface {
	SendInvite(ctx context.Context, email, teamName string) error
}

type MockService struct {
	failureRate float64
	timeout     time.Duration
}

func NewMockService(failureRate float64, timeout time.Duration) *MockService {
	return &MockService{failureRate: failureRate, timeout: timeout}
}

func (m *MockService) SendInvite(ctx context.Context, email, teamName string) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(m.timeout):
	}

	if rand.Float64() < m.failureRate {
		return ErrEmailService
	}

	_ = fmt.Sprintf("invite sent to %s for team %s", email, teamName)
	return nil
}

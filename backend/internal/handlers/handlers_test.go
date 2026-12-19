package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"

	"livepoll/internal/models"
	"livepoll/internal/services"
)

type fakeAuthService struct {
	signupErr error
}

func (f *fakeAuthService) Signup(_ context.Context, email, _ string) (*services.AuthResult, error) {
	if f.signupErr != nil {
		return nil, f.signupErr
	}
	return &services.AuthResult{
		Token: "test-token",
		User:  &models.User{ID: primitive.NewObjectID(), Email: email, CreatedAt: time.Now().UTC()},
	}, nil
}
func (f *fakeAuthService) Login(_ context.Context, email, _ string) (*services.AuthResult, error) {
	return &services.AuthResult{
		Token: "test-token",
		User:  &models.User{ID: primitive.NewObjectID(), Email: email, CreatedAt: time.Now().UTC()},
	}, nil
}
func (f *fakeAuthService) GetUserByID(_ context.Context, id primitive.ObjectID) (*models.User, error) {
	return &models.User{ID: id, Email: "alice@example.com"}, nil
}

type fakeVoteService struct {
	err  error
	view *models.PollView
}

func (f *fakeVoteService) Vote(_ context.Context, _ primitive.ObjectID, _, _ string) (*models.PollView, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.view, nil
}

type fakePollService struct {
	getErr error
	view   *models.PollView
}

func (f *fakePollService) Create(_ context.Context, _ primitive.ObjectID, _ string, _ []string, _ *time.Time) (*models.PollView, error) {
	return f.view, nil
}
func (f *fakePollService) GetByID(_ context.Context, _ primitive.ObjectID) (*models.PollView, error) {
	return f.view, f.getErr
}
func (f *fakePollService) ListMine(_ context.Context, _ primitive.ObjectID) ([]*models.PollView, error) {
	return []*models.PollView{}, nil
}
func (f *fakePollService) Close(_ context.Context, _, _ primitive.ObjectID) (*models.PollView, error) {
	return f.view, nil
}
func (f *fakePollService) Delete(_ context.Context, _, _ primitive.ObjectID) error { return nil }

func TestAuthHandler_SignupValidationAndConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	t.Run("invalid email returns 400 with field error", func(t *testing.T) {
		router := gin.New()
		h := NewAuthHandler(&fakeAuthService{}, logger)
		router.POST("/api/auth/signup", h.Signup)

		req := httptest.NewRequest(http.MethodPost, "/api/auth/signup", bytes.NewBufferString(`{"email":"bad","password":"Password1"}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp models.ErrorResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("invalid json: %v", err)
		}
		if resp.Error.Code != "validation_error" || resp.Error.Fields["email"] == "" {
			t.Fatalf("unexpected error payload: %+v", resp)
		}
	})

	t.Run("duplicate email returns 409", func(t *testing.T) {
		router := gin.New()
		h := NewAuthHandler(&fakeAuthService{signupErr: services.ErrEmailExists}, logger)
		router.POST("/api/auth/signup", h.Signup)

		req := httptest.NewRequest(http.MethodPost, "/api/auth/signup", bytes.NewBufferString(`{"email":"alice@example.com","password":"Password1"}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusConflict {
			t.Fatalf("expected 409, got %d", rec.Code)
		}
	})
}

func TestVoteHandler_AlreadyVotedAndClosed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	voters := services.NewVoterIdentity("test-secret-at-least-16-chars", false)
	pollID := primitive.NewObjectID().Hex()

	cases := []struct {
		name     string
		svcErr   error
		wantCode int
		wantSlug string
	}{
		{name: "already voted", svcErr: services.ErrAlreadyVoted, wantCode: http.StatusConflict, wantSlug: "already_voted"},
		{name: "poll closed", svcErr: services.ErrPollClosed, wantCode: http.StatusConflict, wantSlug: "poll_closed"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			router := gin.New()
			h := NewVoteHandler(&fakeVoteService{err: tc.svcErr}, &fakePollService{}, voters, nil, logger)
			router.POST("/api/polls/:id/vote", h.Vote)

			req := httptest.NewRequest(http.MethodPost, "/api/polls/"+pollID+"/vote", bytes.NewBufferString(`{"optionId":"opt_1"}`))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tc.wantCode {
				t.Fatalf("expected %d, got %d: %s", tc.wantCode, rec.Code, rec.Body.String())
			}
			var resp models.ErrorResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
				t.Fatalf("invalid json: %v", err)
			}
			if resp.Error.Code != tc.wantSlug {
				t.Fatalf("expected error code %q, got %q", tc.wantSlug, resp.Error.Code)
			}
		})
	}
}

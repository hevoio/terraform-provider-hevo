package core

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/hevoio/hevo-go-sdk"
	sdkmock "github.com/hevoio/hevo-go-sdk/tests/mock"
)

// jobStatuses answers each read of job 9 with the next status; the last one repeats. "404" answers
// not found.
func jobStatuses(t *testing.T, statuses ...string) *hevo.Client {
	t.Helper()

	client := hevo.New("k", "s")
	mockClient := sdkmock.NewHTTPClient()
	client.SetHTTPClient(mockClient)
	client.SetMaxRetryAttempts(0)

	var mu sync.Mutex

	mockClient.When(http.MethodGet, "/api/v2/transformer/jobs/9").ThenCall(func(req *http.Request) (*http.Response, error) {
		mu.Lock()
		defer mu.Unlock()

		status := statuses[0]
		if len(statuses) > 1 {
			statuses = statuses[1:]
		}

		if status == "404" {
			return sdkmock.NewResponse(req, http.StatusNotFound, `{"code": "RESOURCE_NOT_FOUND", "message": "gone"}`), nil
		}

		return sdkmock.NewResponse(req, http.StatusOK, fmt.Sprintf(
			`{"code": "Success", "data": {"id": 9, "status": %q, "status_reason": "webhook setup failed"}}`, status)), nil
	})

	return client
}

func TestWaitForTransformationJob(t *testing.T) {
	t.Parallel()

	job, err := WaitForTransformationJob(t.Context(), jobStatuses(t, "INITIALIZING", "INITIALIZING", "ACTIVE"), 9)
	if err != nil || job.Status != "ACTIVE" {
		t.Fatalf("got %q, %v; want ACTIVE", job.Status, err)
	}

	job, err = WaitForTransformationJob(t.Context(), jobStatuses(t, "ENABLING", "FAILED"), 9)
	if err == nil || !strings.Contains(err.Error(), "webhook setup failed") || job.Status != "FAILED" {
		t.Fatalf("got %q, %v; want FAILED with its reason", job.Status, err)
	}
}

func TestWaitForTransformationJobGone(t *testing.T) {
	t.Parallel()

	if err := WaitForTransformationJobGone(t.Context(), jobStatuses(t, "DELETING", "DELETING", "404"), 9); err != nil {
		t.Fatal(err)
	}
}

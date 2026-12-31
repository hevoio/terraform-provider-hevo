package core

import (
	"context"
	"fmt"
	"slices"

	"github.com/hevoio/hevo-go-sdk"
	transformationjobs "github.com/hevoio/hevo-go-sdk/transformation_jobs"
)

// Transformation job statuses the API reports while a create, edit or action is being applied.
var transitionalJobStatuses = []string{
	transformationjobs.JobStatusInitializing,
	transformationjobs.JobStatusEnabling,
	transformationjobs.JobStatusDisabling,
	transformationjobs.JobStatusDeleting,
}

// IsTransitionalJobStatus reports whether a Transformation job is still applying a change.
func IsTransitionalJobStatus(status string) bool {
	return slices.Contains(transitionalJobStatuses, status)
}

// WaitForTransformationJob reads the job until it leaves a transitional status, backing off like
// WaitForPipeline. A FAILED job is returned with an error naming its status reason. Bound it with
// a deadline on ctx.
func WaitForTransformationJob(ctx context.Context, client *hevo.Client, jobID int64) (transformationjobs.Job, error) {
	var job transformationjobs.Job

	err := WaitUntil(ctx, fmt.Sprintf("Transformation job %d", jobID), func(ctx context.Context) (bool, error) {
		resp, err := client.GetTransformationJob().JobID(jobID).Do(ctx)
		if err != nil {
			return false, err
		}

		job = resp.Data

		return !IsTransitionalJobStatus(job.Status), nil
	})
	if err != nil {
		if job.Status != "" {
			return job, fmt.Errorf("transformation job %d still %s: %w", jobID, job.Status, err)
		}

		return job, err
	}

	if job.Status == transformationjobs.JobStatusFailed {
		return job, fmt.Errorf("transformation job %d is FAILED: %s", jobID, job.StatusReason)
	}

	return job, nil
}

// WaitForTransformationJobGone reads the job until it is not found. A deleted job keeps its name
// while it reports DELETING, so a replacement with the same name waits for this.
func WaitForTransformationJobGone(ctx context.Context, client *hevo.Client, jobID int64) error {
	return WaitUntil(ctx, fmt.Sprintf("Transformation job %d to be deleted", jobID), func(ctx context.Context) (bool, error) {
		_, err := client.GetTransformationJob().JobID(jobID).Do(ctx)
		if hevo.IsNotFound(err) {
			return true, nil
		}

		return false, err
	})
}

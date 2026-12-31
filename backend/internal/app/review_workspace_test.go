package app

import "testing"

func TestReviewWorkspacePath(t *testing.T) {
	const projectID = "0e1170fc-d7bc-4fa8-83aa-68154bde6351"
	const reviewID = "3a7471fc-1541-4ad0-a70e-07bcb9934e00"
	tests := []struct {
		name       string
		sourceType string
		want       string
	}{
		{
			name:       "uploaded source",
			sourceType: "upload",
			want:       "projects/" + projectID + "/reviews/" + reviewID + "/source",
		},
		{
			name:       "pasted source",
			sourceType: "paste",
			want:       "projects/" + projectID + "/reviews/" + reviewID + "/source",
		},
		{
			name:       "Git checkout",
			sourceType: "git",
			want:       "projects/" + projectID + "/repository",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := reviewWorkspacePath(projectID, reviewID, test.sourceType); got != test.want {
				t.Fatalf("reviewWorkspacePath() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestReviewWorkspacePathRejectsInvalidIDs(t *testing.T) {
	if got := reviewWorkspacePath("../project", "review", "upload"); got != "" {
		t.Fatalf("invalid IDs produced workspace path %q", got)
	}
}

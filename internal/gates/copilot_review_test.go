package gates

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestVerifySameHeadReviewStateFreshness_LatestNonCompletedBlocksRegardlessOfEarlierCompleted(t *testing.T) {
	t.Run("latest_pending_or_dismissed_after_completed_blocks", func(t *testing.T) {
		for _, latestState := range []string{"PENDING", "DISMISSED"} {
			t.Run(latestState, func(t *testing.T) {
				reviews := []map[string]any{
					{
						"id":           "R1",
						"database_id":  "101",
						"state":        "COMMENTED",
						"commit_oid":   testHead,
						"submitted_at": "2026-11-15T01:00:00Z",
						"body":         "",
						"user":         map[string]any{"login": copilotBot},
					},
					{
						"id":           "R2",
						"database_id":  "102",
						"state":        latestState,
						"commit_oid":   testHead,
						"submitted_at": "2026-11-15T01:05:00Z",
						"body":         "",
						"user":         map[string]any{"login": copilotBot},
					},
				}
				curReviewed, pending, fp := VerifySameHeadReviewStateFreshness(testHead, false, reviews, nil, nil)
				if curReviewed || !pending || fp == "" {
					t.Fatalf("VerifySameHeadReviewStateFreshness(%s) = (%t, %t, %q), want (false, true, non-empty)", latestState, curReviewed, pending, fp)
				}
				res := EvaluateReviewPayload(7, reviews, nil, false, ReviewMeta{HeadRefOID: testHead})
				if res.Passed || res.ReviewState != "WAITING_FOR_REVIEW" || !res.CopilotReviewPending || res.CurrentHeadReviewed || res.StateFingerprint != fp {
					t.Fatalf("EvaluateReviewPayload(%s) = %+v, want WAITING_FOR_REVIEW with fp=%q", latestState, res, fp)
				}
				rawJSON := FormatReviewReportJSON(res)
				var decoded map[string]any
				if err := json.Unmarshal([]byte(rawJSON), &decoded); err != nil {
					t.Fatal(err)
				}
				if gotFP, _ := decoded["state_fingerprint"].(string); gotFP != fp || gotFP == "" {
					t.Fatalf("FormatReviewReportJSON state_fingerprint = %q, want %q", gotFP, fp)
				}
			})
		}
	})

	t.Run("subsequent_completed_after_dismissed_passes", func(t *testing.T) {
		reviews := []map[string]any{
			{
				"id":           "R1",
				"database_id":  "101",
				"state":        "DISMISSED",
				"commit_oid":   testHead,
				"submitted_at": "2026-11-15T01:00:00Z",
				"body":         "",
				"user":         map[string]any{"login": copilotBot},
			},
			{
				"id":           "R2",
				"database_id":  "102",
				"state":        "COMMENTED",
				"commit_oid":   testHead,
				"submitted_at": "2026-11-15T01:05:00Z",
				"body":         "",
				"user":         map[string]any{"login": copilotBot},
			},
		}
		curReviewed, pending, fp := VerifySameHeadReviewStateFreshness(testHead, false, reviews, nil, nil)
		if !curReviewed || pending || fp == "" {
			t.Fatalf("subsequent completed = (%t, %t, %q), want (true, false, non-empty)", curReviewed, pending, fp)
		}
	})

	t.Run("highest_databaseId_tie_break_and_issueComments_in_fingerprint", func(t *testing.T) {
		reviews := []map[string]any{
			{"id": "R2", "database_id": "200", "state": "PENDING", "commit_oid": testHead, "user": map[string]any{"login": copilotBot}},
			{"id": "R1", "database_id": "100", "state": "COMMENTED", "commit_oid": testHead, "user": map[string]any{"login": copilotBot}},
		}
		curReviewed, pending, _ := VerifySameHeadReviewStateFreshness(testHead, false, reviews, nil, nil)
		if curReviewed || !pending {
			t.Fatalf("highest databaseId PENDING must block even if earlier in slice: (%t, %t)", curReviewed, pending)
		}

		ic1 := []map[string]any{{"database_id": "1", "author_association": "OWNER", "author_type": "User", "author": "op", "body": "note"}}
		ic2 := []map[string]any{{"database_id": "1", "author_association": "OWNER", "author_type": "User", "author": "op", "body": "Copilot-Review-Body-Disposition: 200"}}
		fp1 := ComputeSameHeadStateFingerprint(testHead, false, reviews, nil, ic1)
		fp2 := ComputeSameHeadStateFingerprint(testHead, false, reviews, nil, ic2)
		if fp1 == "" || fp2 == "" || fp1 == fp2 {
			t.Fatalf("issueComments disposition marker must affect stateFingerprint: fp1=%q fp2=%q", fp1, fp2)
		}
	})
}

func TestVerifySameHeadReviewStateFreshness_FullMultiPagePostPaginationReVerification(t *testing.T) {
	t.Run("detects_page2_issueComment_disposition_drift_mid_scan", func(t *testing.T) {
		cur := gqlReview(22, "R-cur", "COMMENTED", testHead, detailsBody, copilotBot)
		f := &ghFake{
			head:       testHead,
			permission: "write",
			reviews:    [][]any{{gqlReview(11, "R-old", "COMMENTED", testStale, "", copilotBot)}, {cur}},
			comments: [][]any{
				{gqlIssueComment(1, "NONE", "hi")},
				{map[string]any{
					"databaseId": 2, "body": "Copilot-Review-Body-Disposition: 22", "authorAssociation": "OWNER",
					"author": map[string]any{"login": "op", "__typename": "User"},
				}},
			},
		}
		install(t, f)
		// Mutate page 2 issue comment right when pass 2 begins (call 3 of main GraphQL).
		mutateOnNth(f, isMainGraphQL, 3, func() {
			f.comments[1] = []any{map[string]any{
				"databaseId": 2, "body": "edited-disposition-removed", "authorAssociation": "OWNER",
				"author": map[string]any{"login": "op", "__typename": "User"},
			}}
		})
		res, err := RunGhGraphQLReviewCheck(7, "o/r", ".", false)
		if err != nil || res.Passed || (res.ReviewState != "WAITING_FOR_REVIEW" && res.ReviewState != "ERROR") {
			t.Fatalf("page-2 issueComment drift mid-scan must fail closed: res=%+v err=%v", res, err)
		}
	})

	t.Run("missing_connection_on_pass2_fails_closed_unconditionally", func(t *testing.T) {
		cur := gqlReview(22, "R-cur", "COMMENTED", testHead, "", copilotBot)
		orig := RunGhSubprocessFunc
		t.Cleanup(func() { RunGhSubprocessFunc = orig })
		call := 0
		RunGhSubprocessFunc = func(ctx context.Context, args []string, _ string, _ time.Duration) (int, string, string, error) {
			if len(args) >= 3 && args[2] == "graphql" {
				call++
				pr := map[string]any{
					"headRefOid":     testHead,
					"reviewRequests": map[string]any{"pageInfo": map[string]any{"hasNextPage": false, "endCursor": ""}, "nodes": []any{}},
					"reviews":        map[string]any{"pageInfo": map[string]any{"hasNextPage": false, "endCursor": ""}, "nodes": []any{cur}},
					"reviewThreads":  map[string]any{"pageInfo": map[string]any{"hasNextPage": false, "endCursor": ""}, "nodes": []any{}},
					"comments":       map[string]any{"pageInfo": map[string]any{"hasNextPage": false, "endCursor": ""}, "nodes": []any{}},
				}
				if call%2 == 0 {
					delete(pr, "comments")
				}
				b, _ := json.Marshal(map[string]any{"data": map[string]any{"repository": map[string]any{"pullRequest": pr}}})
				return 0, string(b), "", nil
			}
			return 1, "", "unexpected", nil
		}
		res, err := RunGhGraphQLReviewCheck(7, "o/r", ".", false)
		if err == nil || res.Passed || res.ReviewState != "ERROR" || !strings.Contains(res.Summary, "comments") {
			t.Fatalf("missing connection on pass 2 must fail closed with ERROR: res=%+v err=%v", res, err)
		}
		// RunGhReviewCheck must NOT fall back to REST when pass-1 succeeded and pass-2 re-verification failed.
		topRes := RunGhReviewCheck(7, "o/r", ".", false)
		if topRes.Passed || topRes.ReviewState != "VERIFY_FAILED" || strings.Contains(topRes.Summary, "REST fallback") {
			t.Fatalf("RunGhReviewCheck must fail closed without REST fallback on pass-2 failure: %+v", topRes)
		}
	})

	t.Run("intra_pass_head_drift_between_page0_and_page1_fails_closed", func(t *testing.T) {
		cur := gqlReview(22, "R-cur", "COMMENTED", testHead, "", copilotBot)
		newHead := "ffffffffffffffffffffffffffffffffffffffff"
		f := &ghFake{
			head:    testHead,
			reviews: [][]any{{cur}, {gqlReview(23, "H", "COMMENTED", testHead, "", "human")}},
		}
		install(t, f)
		// Mutate head on call 2 (page 1 of pass-1) so pass-1 page 0 and page 1 have different heads.
		mutateOnNth(f, isMainGraphQL, 2, func() { f.head = newHead })
		res, err := RunGhGraphQLReviewCheck(7, "o/r", ".", false)
		if err != nil || res.Passed || res.ReviewState != "WAITING_FOR_REVIEW" || !strings.Contains(res.Summary, "head changed") {
			t.Fatalf("intra-pass head drift must fail closed with WAITING_FOR_REVIEW: res=%+v err=%v", res, err)
		}
	})

	t.Run("malformed_nodes_or_hasNextPage_fails_closed", func(t *testing.T) {
		orig := RunGhSubprocessFunc
		t.Cleanup(func() { RunGhSubprocessFunc = orig })
		RunGhSubprocessFunc = func(ctx context.Context, args []string, _ string, _ time.Duration) (int, string, string, error) {
			pr := map[string]any{
				"headRefOid":     testHead,
				"reviewRequests": map[string]any{"pageInfo": map[string]any{"hasNextPage": false, "endCursor": ""}, "nodes": []any{}},
				"reviews":        map[string]any{"pageInfo": map[string]any{"hasNextPage": "not-a-bool", "endCursor": ""}, "nodes": []any{}},
				"reviewThreads":  map[string]any{"pageInfo": map[string]any{"hasNextPage": false, "endCursor": ""}, "nodes": []any{}},
				"comments":       map[string]any{"pageInfo": map[string]any{"hasNextPage": false, "endCursor": ""}, "nodes": []any{}},
			}
			b, _ := json.Marshal(map[string]any{"data": map[string]any{"repository": map[string]any{"pullRequest": pr}}})
			return 0, string(b), "", nil
		}
		res, err := RunGhGraphQLReviewCheck(7, "o/r", ".", false)
		if err == nil || res.Passed || res.ReviewState != "ERROR" {
			t.Fatalf("non-boolean hasNextPage must fail closed: res=%+v err=%v", res, err)
		}
	})

	t.Run("null_nodes_arrays_fail_closed_at_all_three_validation_points", func(t *testing.T) {
		cases := []struct {
			name string
			stub func(args []string) map[string]any
		}{
			{
				name: "connection_nodes_null",
				stub: func(_ []string) map[string]any {
					pr := map[string]any{
						"headRefOid":     testHead,
						"reviewRequests": map[string]any{"pageInfo": map[string]any{"hasNextPage": false, "endCursor": ""}, "nodes": []any{}},
						"reviews":        map[string]any{"pageInfo": map[string]any{"hasNextPage": false, "endCursor": ""}, "nodes": []any{}},
						"reviewThreads":  map[string]any{"pageInfo": map[string]any{"hasNextPage": false, "endCursor": ""}, "nodes": nil},
						"comments":       map[string]any{"pageInfo": map[string]any{"hasNextPage": false, "endCursor": ""}, "nodes": []any{}},
					}
					return map[string]any{"data": map[string]any{"repository": map[string]any{"pullRequest": pr}}}
				},
			},
			{
				name: "thread_comments_nodes_null",
				stub: func(_ []string) map[string]any {
					pr := map[string]any{
						"headRefOid":     testHead,
						"reviewRequests": map[string]any{"pageInfo": map[string]any{"hasNextPage": false, "endCursor": ""}, "nodes": []any{}},
						"reviews":        map[string]any{"pageInfo": map[string]any{"hasNextPage": false, "endCursor": ""}, "nodes": []any{}},
						"reviewThreads": map[string]any{
							"pageInfo": map[string]any{"hasNextPage": false, "endCursor": ""},
							"nodes": []any{map[string]any{
								"id":         "T1",
								"isResolved": false,
								"comments":   map[string]any{"pageInfo": map[string]any{"hasNextPage": false, "endCursor": ""}, "nodes": nil},
							}},
						},
						"comments": map[string]any{"pageInfo": map[string]any{"hasNextPage": false, "endCursor": ""}, "nodes": []any{}},
					}
					return map[string]any{"data": map[string]any{"repository": map[string]any{"pullRequest": pr}}}
				},
			},
			{
				name: "paginated_thread_comments_nodes_null",
				stub: func(args []string) map[string]any {
					joined := strings.Join(args, " ")
					if strings.Contains(joined, "threadCommentsCursor") {
						return map[string]any{"data": map[string]any{"node": map[string]any{
							"comments": map[string]any{"pageInfo": map[string]any{"hasNextPage": false, "endCursor": ""}, "nodes": nil},
						}}}
					}
					pr := map[string]any{
						"headRefOid":     testHead,
						"reviewRequests": map[string]any{"pageInfo": map[string]any{"hasNextPage": false, "endCursor": ""}, "nodes": []any{}},
						"reviews":        map[string]any{"pageInfo": map[string]any{"hasNextPage": false, "endCursor": ""}, "nodes": []any{}},
						"reviewThreads": map[string]any{
							"pageInfo": map[string]any{"hasNextPage": false, "endCursor": ""},
							"nodes": []any{map[string]any{
								"id":         "T1",
								"isResolved": false,
								"comments":   map[string]any{"pageInfo": map[string]any{"hasNextPage": true, "endCursor": "C1"}, "nodes": []any{}},
							}},
						},
						"comments": map[string]any{"pageInfo": map[string]any{"hasNextPage": false, "endCursor": ""}, "nodes": []any{}},
					}
					return map[string]any{"data": map[string]any{"repository": map[string]any{"pullRequest": pr}}}
				},
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				orig := RunGhSubprocessFunc
				t.Cleanup(func() { RunGhSubprocessFunc = orig })
				RunGhSubprocessFunc = func(ctx context.Context, args []string, _ string, _ time.Duration) (int, string, string, error) {
					b, _ := json.Marshal(tc.stub(args))
					return 0, string(b), "", nil
				}
				res, err := RunGhGraphQLReviewCheck(7, "o/r", ".", false)
				if err == nil || res.Passed || res.ReviewState != "ERROR" {
					t.Fatalf("%s must fail closed with ERROR: res=%+v err=%v", tc.name, res, err)
				}
			})
		}
	})
}

-- What is said about an open pull request of tada, and the runs that answer it
-- (TASK-21.19). internal/promotion reads GitHub and stores it, and cannot start a
-- run. internal/pipeline starts and stops the runs, and never talks to GitHub.

-- name: StartPullWatch :exec
INSERT INTO pull_watch (repository_id, pull_request_number) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: GetPullWatch :one
SELECT * FROM pull_watch WHERE repository_id = $1 AND pull_request_number = $2;

-- name: SetPullRead :exec
UPDATE pull_watch SET read_until = $3 WHERE repository_id = $1 AND pull_request_number = $2;

-- name: SetPullHead :exec
UPDATE pull_watch SET head_commit = @head_commit::text WHERE repository_id = @repository_id AND pull_request_number = @pull_request_number;

-- name: SetPullChecks :exec
-- judged is a commit whose checks have all ended, or nothing.
UPDATE pull_watch SET checks_seen_at = now(), checks_commit = coalesce(sqlc.narg(judged)::text, checks_commit)
WHERE repository_id = @repository_id AND pull_request_number = @pull_request_number;

-- name: SetPullExhausted :execrows
UPDATE pull_watch SET exhausted_at = now() WHERE repository_id = $1 AND pull_request_number = $2 AND exhausted_at IS NULL;

-- name: ListKnownFeedback :many
SELECT source_id FROM pull_feedback WHERE repository_id = $1 AND pull_request_number = $2 AND kind = $3;

-- name: AddFeedback :execrows
-- What was read first counts. A later change of a comment does not.
INSERT INTO pull_feedback (repository_id, pull_request_number, kind, source_id, counts, author, about, text, commit_sha)
VALUES (@repository_id, @pull_request_number, @kind, @source_id, @counts, @author, @about, @text, sqlc.narg(commit_sha))
ON CONFLICT DO NOTHING;

-- name: AddConflict :execrows
-- Once for each end of the pull request, also when main moves on. Not if a run has
-- tried this one already, because of something else that was said.
INSERT INTO pull_feedback (repository_id, pull_request_number, kind, source_id, counts, text, commit_sha)
SELECT @repository_id, @pull_request_number, 'conflict', @head_commit::text, @counts, @text, @head_commit::text
WHERE NOT EXISTS (SELECT FROM pull_followups f WHERE f.repository_id = @repository_id AND f.pull_request_number = @pull_request_number
                  AND f.head_commit = @head_commit::text AND f.conflict_files <> '{}')
ON CONFLICT DO NOTHING;

-- name: DropConflict :exec
-- main moved again, and the pull request fits.
DELETE FROM pull_feedback WHERE repository_id = $1 AND pull_request_number = $2 AND kind = 'conflict' AND followup_run_id IS NULL;

-- name: GetFollowup :one
SELECT * FROM pull_followups WHERE run_id = $1;

-- name: ListBusyPulls :many
-- The pull requests with a run that answers something, or whose answer waits for
-- a person or for its place on the product.
SELECT DISTINCT f.pull_request_number FROM pull_followups f JOIN runs r ON r.id = f.run_id
WHERE f.repository_id = $1 AND (r.ended_at IS NULL OR r.status = 'succeeded' AND r.staging_tree IS NOT NULL AND r.withdrawn_at IS NULL
    AND NOT EXISTS (SELECT FROM promotions p WHERE p.run_id = r.id AND p.status <> 'opening'));

-- name: ListFollowupsToTell :many
-- The runs that have ended, and of which the pull request says nothing yet. One
-- whose change waits for a person is not here.
SELECT f.run_id, f.pull_request_number, f.number, f.rounds, f.conflict_files, r.status, coalesce(r.end_kind, '')::text AS end_kind, (r.withdrawn_at IS NOT NULL)::boolean AS withdrawn,
       coalesce(r.staging_tree, '')::text AS staging_tree, r.notes, coalesce(a.decision, '')::text AS decision,
       (i.public OR EXISTS (SELECT FROM product_looks l WHERE l.repository_id = f.repository_id AND l.looked_at IS NOT NULL AND l.private))::boolean AS note_may_show,
       EXISTS (SELECT FROM promotions p WHERE p.run_id = r.id AND p.status = 'open')::boolean AS promoted,
       EXISTS (SELECT FROM promotions p WHERE p.repository_id = f.repository_id AND p.pull_request_number = f.pull_request_number AND p.status = 'open')::boolean AS still_open,
       (SELECT count(*) FROM pull_feedback b WHERE b.followup_run_id = r.id AND b.kind NOT IN ('check', 'conflict')) AS comments,
       (SELECT count(*) FROM pull_feedback b WHERE b.followup_run_id = r.id AND b.kind = 'check') AS checks,
       ARRAY(SELECT g.gate FROM gate_results g WHERE g.outcome NOT IN ('passed', 'warned', 'quarantined') AND g.step_id = (
           SELECT s.id FROM steps s WHERE s.run_id = r.id AND EXISTS (SELECT FROM gate_results own WHERE own.step_id = s.id)
           ORDER BY s.started_at DESC, s.attempt DESC LIMIT 1) ORDER BY g.id)::text[] AS failed_gates
FROM pull_followups f JOIN runs r ON r.id = f.run_id JOIN work_items i ON i.id = r.work_item_id LEFT JOIN approvals a ON a.run_id = r.id AND a.tree_hash = r.staging_tree
WHERE f.repository_id = $1 AND f.commented_at IS NULL AND r.ended_at IS NOT NULL
  AND (r.status <> 'succeeded' OR r.staging_tree IS NULL OR r.withdrawn_at IS NOT NULL
       OR EXISTS (SELECT FROM promotions p WHERE p.run_id = r.id AND p.status <> 'opening'))
ORDER BY f.created_at;

-- name: SetFollowupTold :exec
UPDATE pull_followups SET commented_at = now() WHERE run_id = $1 AND commented_at IS NULL;

-- name: ListExhaustedPulls :many
-- Something new was said after the last round. Nothing starts any more.
SELECT w.pull_request_number, p.run_id FROM pull_watch w
JOIN promotions p ON p.repository_id = w.repository_id AND p.pull_request_number = w.pull_request_number AND p.status = 'open'
WHERE w.repository_id = $1 AND w.exhausted_at IS NULL
  AND EXISTS (SELECT FROM pull_feedback b WHERE b.repository_id = w.repository_id AND b.pull_request_number = w.pull_request_number AND b.counts AND b.followup_run_id IS NULL
              AND (b.commit_sha IS NULL OR b.commit_sha = w.head_commit))
  AND EXISTS (SELECT FROM pull_followups f WHERE f.repository_id = w.repository_id AND f.pull_request_number = w.pull_request_number AND f.number >= f.rounds)
  AND NOT EXISTS (SELECT FROM pull_followups f JOIN runs r ON r.id = f.run_id
                  WHERE f.repository_id = w.repository_id AND f.pull_request_number = w.pull_request_number AND f.commented_at IS NULL)
ORDER BY 1;

-- name: ListFollowupsWithoutPull :many
-- Changes that were made for a pull request that is not open any more.
SELECT r.id FROM pull_followups f JOIN runs r ON r.id = f.run_id
WHERE f.repository_id = $1 AND r.status = 'succeeded' AND r.staging_tree IS NOT NULL AND r.withdrawn_at IS NULL
  AND NOT EXISTS (SELECT FROM promotions p WHERE p.run_id = r.id)
  AND NOT EXISTS (SELECT FROM promotions p WHERE p.repository_id = f.repository_id AND p.pull_request_number = f.pull_request_number AND p.status = 'open')
ORDER BY f.created_at;

-- name: ForgetPullFeedback :exec
-- What nobody answered in a pull request that is not open any more.
DELETE FROM pull_feedback b WHERE b.repository_id = $1 AND b.followup_run_id IS NULL
  AND NOT EXISTS (SELECT FROM promotions p WHERE p.repository_id = b.repository_id AND p.pull_request_number = b.pull_request_number AND p.status = 'open');

-- name: ListEndedWatches :many
SELECT w.pull_request_number, coalesce(w.head_commit, '')::text AS head_commit FROM pull_watch w WHERE w.repository_id = $1
  AND NOT EXISTS (SELECT FROM promotions p WHERE p.repository_id = w.repository_id AND p.pull_request_number = w.pull_request_number AND p.status = 'open');

-- name: EndPullWatch :exec
DELETE FROM pull_watch WHERE repository_id = $1 AND pull_request_number = $2;

-- name: GetBranchOfPull :one
SELECT coalesce(p.branch, 'tada/' || p.run_id)::text AS branch FROM promotions p WHERE p.repository_id = $1 AND p.pull_request_number = $2 AND p.status = 'open' LIMIT 1;

-- name: ReplacePromotion :execrows
-- The pull request has the change of a later run now.
UPDATE promotions p SET status = 'replaced' FROM pull_followups f
WHERE f.run_id = @run_id AND p.repository_id = f.repository_id AND p.pull_request_number = f.pull_request_number AND p.status = 'open' AND p.run_id <> f.run_id;

-- name: FreeFeedback :exec
-- The change of a run came too late for the pull request, so the next run gets
-- what it answered.
UPDATE pull_feedback SET followup_run_id = NULL WHERE followup_run_id = @run_id::uuid;

-- name: ListPullsToAnswer :many
-- The open pull requests about which something was said, and for the last time a
-- while ago, so that one run answers all of it. Not while a run answers already,
-- while something is paused, or if a person has taken the item. A failed check
-- and a conflict count only for the newest commit.
SELECT p.run_id, p.repository_id, p.pull_request_number::integer AS pull_request_number, w.head_commit::text AS head_commit, r.work_item_id, r.settings, r.started_by,
       coalesce((SELECT max(f.number) FROM pull_followups f WHERE f.repository_id = p.repository_id AND f.pull_request_number = p.pull_request_number), 0)::integer AS followups,
       ARRAY(SELECT b.role FROM role_bindings b WHERE b.person_id = r.started_by)::text[] AS roles, s.data_level, s.real_model_in_work
FROM promotions p JOIN pull_watch w ON w.repository_id = p.repository_id AND w.pull_request_number = p.pull_request_number
JOIN runs r ON r.id = p.run_id JOIN work_items i ON i.id = r.work_item_id JOIN repositories s ON s.id = p.repository_id CROSS JOIN run_controls c
WHERE p.status = 'open' AND r.withdrawn_at IS NULL AND w.head_commit IS NOT NULL AND s.paused_at IS NULL AND c.paused_at IS NULL
  AND i.state IN ('in_progress', 'needs_person') AND NOT EXISTS (SELECT FROM actors a WHERE a.id = i.taken_by AND a.kind <> 'tada')
  AND coalesce(r.settings->>'gateway_mode', 'live') <> 'replay'
  AND (SELECT max(b.seen_at) FROM pull_feedback b WHERE b.repository_id = p.repository_id AND b.pull_request_number = p.pull_request_number AND b.counts AND b.followup_run_id IS NULL
       AND (b.commit_sha IS NULL OR b.commit_sha = w.head_commit)) < now() - make_interval(secs => @quiet_seconds::integer)
  AND NOT EXISTS (SELECT FROM runs o WHERE o.work_item_id = i.id AND o.ended_at IS NULL)
  AND NOT EXISTS (SELECT FROM pull_followups f JOIN runs o ON o.id = f.run_id
                  WHERE f.repository_id = p.repository_id AND f.pull_request_number = p.pull_request_number AND f.commented_at IS NULL)
ORDER BY p.created_at, p.id;

-- name: CreateFollowupRun :exec
-- As the run before it, with the limits of now. A person has seen its text already.
INSERT INTO runs (id, work_item_id, title, body, backlog, started_by, settings, mode, reads_elsewhere, work_type, review_policy, review_from, cost_limit_microeuro, step_limit, try_seconds, quiet_seconds)
SELECT @id, r.work_item_id, r.title, r.body, r.backlog, r.started_by, r.settings, r.mode, r.reads_elsewhere, r.work_type, r.review_policy, r.review_from, c.run_cost_microeuro, c.step_limit, c.try_seconds, c.quiet_seconds
FROM runs r, run_controls c WHERE r.id = @of_run_id;

-- name: CreateFollowup :exec
INSERT INTO pull_followups (run_id, of_run_id, repository_id, pull_request_number, number, rounds, head_commit)
VALUES (@run_id, @of_run_id::uuid, @repository_id, @pull_request_number, @number, @rounds, @head_commit);

-- name: TakeFeedback :execrows
UPDATE pull_feedback b SET followup_run_id = f.run_id FROM pull_followups f
WHERE f.run_id = @run_id AND b.repository_id = f.repository_id AND b.pull_request_number = f.pull_request_number AND b.counts AND b.followup_run_id IS NULL
  AND (b.commit_sha IS NULL OR b.commit_sha = f.head_commit);

-- name: BeginFollowup :one
-- Somebody can have pushed while the run waited for its place. With its first step,
-- the commit is fixed, or when main was merged into it.
UPDATE pull_followups f SET head_commit = coalesce(
    (SELECT w.head_commit FROM pull_watch w WHERE w.repository_id = f.repository_id AND w.pull_request_number = f.pull_request_number
     AND f.conflict_files = '{}' AND NOT EXISTS (SELECT FROM steps s WHERE s.run_id = f.run_id)), f.head_commit)
WHERE f.run_id = $1 RETURNING f.head_commit, f.pull_request_number;

-- name: SetConflictFiles :exec
UPDATE pull_followups SET conflict_files = coalesce(@files::text[], '{}') WHERE run_id = @run_id;

-- name: ListFeedbackOfRun :many
SELECT kind, author, about, text, seen_at FROM pull_feedback WHERE followup_run_id = @run_id::uuid ORDER BY id;

-- name: ListFollowupsToStop :many
-- The pull request was merged or closed.
SELECT f.run_id, f.pull_request_number FROM pull_followups f JOIN runs r ON r.id = f.run_id
WHERE r.ended_at IS NULL
  AND NOT EXISTS (SELECT FROM promotions p WHERE p.repository_id = f.repository_id AND p.pull_request_number = f.pull_request_number AND p.status = 'open');

-- name: SetNotes :exec
-- What the pull request says about a run that ends without a change.
UPDATE runs SET notes = $2 WHERE id = $1 AND ended_at IS NULL;

-- name: HasOpenPull :one
SELECT EXISTS (SELECT FROM promotions p JOIN runs r ON r.id = p.run_id WHERE r.work_item_id = $1 AND p.status IN ('opening', 'open'))::boolean;

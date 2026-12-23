-- Pull requests of people that name or complete items: internal/promotion/items.go
-- reads them, and internal/backlog/pull.go has the rules.

-- name: GetItemPullWatch :one
SELECT since, pulls_until, watched_at FROM item_pull_watch WHERE repository_id = $1;

-- name: SetItemPullWatch :exec
-- The first call decides since when pull requests count.
INSERT INTO item_pull_watch (repository_id, since, pulls_until) VALUES (@repository_id, @pulls_until, @pulls_until)
ON CONFLICT (repository_id) DO UPDATE SET pulls_until = excluded.pulls_until, watched_at = now();

-- name: ListItemPulls :many
SELECT item_number, completes FROM item_pulls WHERE repository_id = $1 AND pull_request_number = $2;

-- name: AddItemPull :execrows
-- Nothing when the line is known already.
INSERT INTO item_pulls (repository_id, pull_request_number, item_number, completes, author, merged_at, result)
VALUES (@repository_id, @pull_request_number, @item_number, @completes, sqlc.narg(author), @merged_at, @result)
ON CONFLICT DO NOTHING;

-- name: SetItemPullResult :exec
UPDATE item_pulls SET result = @result
WHERE repository_id = @repository_id AND pull_request_number = @pull_request_number AND item_number = @item_number AND completes;

-- name: ListWaitingItemPulls :many
SELECT pull_request_number, item_number, author FROM item_pulls WHERE repository_id = $1 AND result = 'waits' ORDER BY merged_at, item_number;

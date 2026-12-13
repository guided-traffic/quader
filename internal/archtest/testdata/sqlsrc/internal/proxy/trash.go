package proxy

const touch = `UPDATE items SET updated_at = now() WHERE id = $1`

const touchLive = `UPDATE items SET updated_at = now() WHERE id = $1 AND trashed_at IS NULL`

const counted = `-- trash: a download before the trash still counts.
UPDATE item_download_stats s SET downloads = downloads + 1 FROM items i WHERE i.id = s.item_id`

const message = "the items of the folder are listed"

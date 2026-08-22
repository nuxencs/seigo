CREATE INDEX source_items_media_title_idx ON source_items (media_type, title, release_year, id);
CREATE INDEX source_items_title_idx ON source_items (title, release_year, id);
CREATE INDEX source_matches_status_idx ON source_matches (status, source_item_id);

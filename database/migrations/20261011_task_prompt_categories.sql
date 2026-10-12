-- Also performed on backend startup. Preserve prompt content and defaults.
UPDATE prompt_templates SET category = 'chapter_outline', is_active = 1
WHERE prompt_key = 'volume.chapter_outline.next_batch.json.v2';
UPDATE prompt_templates SET category = 'remove', is_active = 1
WHERE prompt_key = 'editing.trace_removal.system';
UPDATE prompt_templates SET category = 'review', is_active = 1
WHERE prompt_key = 'editing.manuscript_review.system';

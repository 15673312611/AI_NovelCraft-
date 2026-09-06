-- Cleanup prompts that are outside the current long-form novel active chain
-- Background:
-- 1. 20260323_reseed_recent_prompt_templates.sql has already been executed.
-- 2. This cleanup keeps the current long-form active chain used by outline generation,
--    volume planning, writing, and writing-page planning helpers.
-- 3. It removes revision / optimization prompts that are not part of the audited main chain.

SET NAMES utf8mb4;

START TRANSACTION;

DELETE FROM `prompt_templates`
WHERE `prompt_key` IN (
  'novel.outline.revision',
  'novel.outline.optimization',
  'volume.outline.optimization',
  'volume.blueprint.modification.context'
);

COMMIT;

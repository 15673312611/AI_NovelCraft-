-- Read-only audit for abnormal novel-management counts.
-- Run against the target ai_novel database before any cleanup decision.

-- 1. Per-novel counts. The chapter-outline count only includes outlines whose
--    volume still exists and belongs to the same novel.
SELECT
    n.id AS novel_id,
    n.title,
    COALESCE(v.volume_count, 0) AS volume_count,
    COALESCE(o.raw_outline_count, 0) AS raw_outline_count,
    COALESCE(o.valid_outline_count, 0) AS valid_outline_count,
    COALESCE(g.graph_foreshadow_count, 0) AS graph_foreshadow_count,
    COALESCE(l.legacy_foreshadow_count, 0) AS legacy_foreshadow_count,
    COALESCE(w.world_term_count, 0) AS world_term_count
FROM novels n
LEFT JOIN (
    SELECT novel_id, COUNT(*) AS volume_count
    FROM novel_volumes
    GROUP BY novel_id
) v ON v.novel_id = n.id
LEFT JOIN (
    SELECT
        o.novel_id,
        COUNT(*) AS raw_outline_count,
        SUM(v.id IS NOT NULL AND v.novel_id = o.novel_id) AS valid_outline_count
    FROM volume_chapter_outlines o
    LEFT JOIN novel_volumes v ON v.id = o.volume_id
    GROUP BY o.novel_id
) o ON o.novel_id = n.id
LEFT JOIN (
    SELECT novel_id, COUNT(*) AS graph_foreshadow_count
    FROM graph_foreshadowing
    GROUP BY novel_id
) g ON g.novel_id = n.id
LEFT JOIN (
    SELECT novel_id, COUNT(*) AS legacy_foreshadow_count
    FROM novel_foreshadowing
    GROUP BY novel_id
) l ON l.novel_id = n.id
LEFT JOIN (
    SELECT novel_id, COUNT(*) AS world_term_count
    FROM novel_world_dictionary
    GROUP BY novel_id
) w ON w.novel_id = n.id
ORDER BY
    GREATEST(
        COALESCE(v.volume_count, 0),
        COALESCE(o.raw_outline_count, 0),
        COALESCE(g.graph_foreshadow_count, 0),
        COALESCE(l.legacy_foreshadow_count, 0),
        COALESCE(w.world_term_count, 0)
    ) DESC,
    n.id DESC;

-- 2. Classify chapter-outline orphans. Do not delete from this result
--    automatically: a missing volume may be intentional historical data.
SELECT 'missing_volume' AS issue, COUNT(*) AS row_count
FROM volume_chapter_outlines o
LEFT JOIN novel_volumes v ON v.id = o.volume_id
WHERE v.id IS NULL
UNION ALL
SELECT 'volume_novel_mismatch' AS issue, COUNT(*) AS row_count
FROM volume_chapter_outlines o
INNER JOIN novel_volumes v ON v.id = o.volume_id
WHERE v.novel_id <> o.novel_id
UNION ALL
SELECT 'missing_novel' AS issue, COUNT(*) AS row_count
FROM volume_chapter_outlines o
LEFT JOIN novels n ON n.id = o.novel_id
WHERE n.id IS NULL;

-- 3. Classify graph and legacy foreshadowing rows whose novel no longer
--    exists. This is also read-only and intentionally has no DELETE clause.
SELECT 'graph_missing_novel' AS issue, COUNT(*) AS row_count
FROM graph_foreshadowing f
LEFT JOIN novels n ON n.id = f.novel_id
WHERE n.id IS NULL
UNION ALL
SELECT 'legacy_missing_novel' AS issue, COUNT(*) AS row_count
FROM novel_foreshadowing f
LEFT JOIN novels n ON n.id = f.novel_id
WHERE n.id IS NULL;

-- 4. Detect repeated graph rows with the same novel, chapter, and content.
--    These are candidates for a separate backup-and-review cleanup.
SELECT novel_id, introduced_chapter, content, COUNT(*) AS duplicate_count
FROM graph_foreshadowing
WHERE NULLIF(TRIM(content), '') IS NOT NULL
GROUP BY novel_id, introduced_chapter, content
HAVING COUNT(*) > 1
ORDER BY duplicate_count DESC, novel_id, introduced_chapter;

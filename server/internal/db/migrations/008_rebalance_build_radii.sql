UPDATE structures
SET build_radius = CASE kind
    WHEN 'watchtower' THEN 8
    WHEN 'outpost' THEN 12
    ELSE build_radius
END
WHERE (kind = 'watchtower' AND build_radius <> 8)
   OR (kind = 'outpost' AND build_radius <> 12);

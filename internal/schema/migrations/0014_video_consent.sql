UPDATE races
SET details = replace(details, '视频展示需另行授权并经审核。', '比赛开启视频公开后，已授权的上榜视频会自动展示。')
WHERE xinda AND details LIKE '%视频展示需另行授权并经审核。%';

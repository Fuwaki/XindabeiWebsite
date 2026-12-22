UPDATE races
SET details = replace(details, '连续行驶两圈', '连续行驶一圈')
WHERE xinda AND details LIKE '%连续行驶两圈%';

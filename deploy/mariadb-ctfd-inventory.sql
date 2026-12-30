-- Metadata view for the CTFd lab. Grant the collector SELECT on this view only.
CREATE DATABASE IF NOT EXISTS dartex_inventory;

CREATE SQL SECURITY DEFINER VIEW dartex_inventory.schema_counts AS
SELECT smeta.SCHEMA_NAME AS schema_name,
       COUNT(CASE WHEN tmeta.TABLE_TYPE = 'BASE TABLE' THEN 1 END) AS table_count,
       COUNT(CASE WHEN tmeta.TABLE_TYPE = 'VIEW' THEN 1 END) AS view_count
FROM information_schema.SCHEMATA AS smeta
LEFT JOIN information_schema.TABLES AS tmeta
  ON tmeta.TABLE_SCHEMA = smeta.SCHEMA_NAME
WHERE smeta.SCHEMA_NAME = 'ctfd'
GROUP BY smeta.SCHEMA_NAME;

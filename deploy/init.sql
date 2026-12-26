CREATE ROLE "report-reader" LOGIN PASSWORD 'fixture';
CREATE ROLE "report-auditor" NOLOGIN;
CREATE ROLE dartex LOGIN PASSWORD 'inventory';
CREATE TABLE daily_totals (region text, orders integer);
INSERT INTO daily_totals VALUES ('North', 84), ('South', 42);
GRANT SELECT ON daily_totals TO "report-reader";

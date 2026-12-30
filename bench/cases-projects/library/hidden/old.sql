CREATE TABLE books(id INTEGER PRIMARY KEY, title, author, copies);
CREATE TABLE members(id INTEGER PRIMARY KEY, name);
CREATE TABLE loans(id INTEGER PRIMARY KEY, book, member, lent, due, back);
INSERT INTO books VALUES (1,'Gaia','X. Yu',2),(2,'Beta','X. Yu',1),(3,'Alma','B. Ode',4),(4,'Unread','B. Ode',4);
INSERT INTO members VALUES (1,'dora'),(2,'carl');
INSERT INTO loans VALUES (1,1,1,'2025-12-30','2026-01-13',NULL),(2,3,1,'2026-01-02','2026-01-16','2026-01-10'),(3,3,2,'2026-01-02','2026-01-16',NULL),(4,1,2,'2026-01-02','2026-01-16',NULL),(5,2,1,'2026-01-03','2026-01-17','2026-01-04'),(6,2,1,'2025-11-03','2025-11-17','2025-11-04');

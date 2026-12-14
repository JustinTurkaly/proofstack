-- The setup the reset point keeps: one table and one welcome note.
CREATE TABLE notes (id serial PRIMARY KEY, text text NOT NULL);
INSERT INTO notes (text) VALUES ('welcome');

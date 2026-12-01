"""Isolated real SQLite regression; no user database is opened."""
import sqlite3
import unittest
from sqlite_helper import operation_mutate_rows

class AgentGuardedMutationTests(unittest.TestCase):
    def setUp(self):
        self.db = sqlite3.connect(":memory:")
        self.db.execute("CREATE TABLE items(id INTEGER PRIMARY KEY, val TEXT)")
        self.db.execute("CREATE TABLE other(id INTEGER PRIMARY KEY)")
        self.db.commit()
    def tearDown(self):
        self.db.close()
    def mutate(self, name, *ops):
        return operation_mutate_rows(self.db, {"name": name, "agent_guarded": True, "mutations": ops}, False)
    def denied(self, name, *ops):
        with self.assertRaises(ValueError):
            self.mutate(name, *ops)
        self.db.rollback()
    def test_crud_and_atomic_rollback(self):
        self.mutate("items", {"action": "insert", "values": {"id": 1, "val": "x"}})
        self.mutate("items", {"action": "update", "identity": {"id": 1}, "values": {"val": "y"}})
        self.denied("items", {"action": "insert", "values": {"id": 2, "val": "z"}}, {"action": "delete", "identity": {"id": 999}})
        self.assertEqual(self.db.execute("SELECT * FROM items").fetchall(), [(1, "y")])
        self.mutate("items", {"action": "delete", "identity": {"id": 1}})
        self.assertEqual(self.db.execute("SELECT * FROM items").fetchall(), [])
    def test_trigger_and_foreign_keys(self):
        self.db.execute("CREATE TRIGGER tr AFTER INSERT ON items BEGIN INSERT INTO other VALUES (new.id); END")
        self.denied("items", {"action": "insert", "values": {"id": 1}})
        self.assertEqual(self.db.execute("SELECT * FROM other").fetchall(), [])
        self.db.execute("DROP TRIGGER tr")
        self.db.execute("CREATE TABLE child(id INTEGER PRIMARY KEY REFERENCES items(id) ON DELETE CASCADE)")
        self.denied("items", {"action": "insert", "values": {"id": 1}})
        self.denied("child", {"action": "insert", "values": {"id": 1}})
    def test_conflict_replace_cannot_implicitly_delete(self):
        self.db.execute("CREATE TABLE unique_items(id INTEGER PRIMARY KEY, code TEXT UNIQUE ON CONFLICT REPLACE)")
        self.db.execute("INSERT INTO unique_items VALUES (1, 'x'), (2, 'y')")
        self.db.commit()
        self.denied("unique_items", {"action": "insert", "values": {"id": 3, "code": "x"}})
        self.denied("unique_items", {"action": "update", "identity": {"id": 2}, "values": {"code": "x"}})
        self.assertEqual(self.db.execute("SELECT * FROM unique_items ORDER BY id").fetchall(), [(1, "x"), (2, "y")])
    def test_shadow(self):
        try:
            self.db.execute("CREATE VIRTUAL TABLE search USING fts5(body)")
        except sqlite3.OperationalError:
            self.skipTest("FTS5 unavailable")
        self.denied("search_data", {"action": "delete", "identity": {"id": 1}})

if __name__ == "__main__":
    unittest.main()

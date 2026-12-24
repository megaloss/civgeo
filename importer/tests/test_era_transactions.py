"""Transactional Era reward tests against an explicitly disposable PostgreSQL DB.

Set CIV_TEST_DATABASE_URL to run them. Temporary tables isolate every connection;
no persistent game tables are read or changed.
"""

from __future__ import annotations

import json
import os
import unittest
import uuid
from contextlib import contextmanager
from typing import Any, Iterator

import psycopg

from importer.era import grant_era_rewards
from importer.worker import award_expansion_era

STARTER = {"food": 20, "wood": 20, "stone": 10, "science": 0}


@contextmanager
def disposable_era_db() -> Iterator[psycopg.Connection[Any]]:
    database_url = os.environ["CIV_TEST_DATABASE_URL"]
    conn = psycopg.connect(database_url)
    try:
        with conn.cursor() as cur:
            cur.execute(
                """
                CREATE TEMP TABLE players (
                    id UUID PRIMARY KEY,
                    era_score INT NOT NULL,
                    resources JSONB NOT NULL,
                    beacon_buff_expires_at TIMESTAMPTZ
                );
                CREATE TEMP TABLE player_era_rewards (
                    player_id UUID NOT NULL,
                    era INT NOT NULL,
                    reward JSONB NOT NULL,
                    PRIMARY KEY (player_id, era)
                );
                CREATE TEMP TABLE structures (
                    id UUID PRIMARY KEY,
                    builder_id UUID
                );
                CREATE TEMP TABLE structure_shares (
                    structure_id UUID NOT NULL,
                    player_id UUID NOT NULL,
                    wood INT NOT NULL DEFAULT 0,
                    stone INT NOT NULL DEFAULT 0,
                    food INT NOT NULL DEFAULT 0,
                    granary_food_fed INT NOT NULL DEFAULT 0
                );
                """
            )
        conn.commit()
        yield conn
    finally:
        conn.close()


def add_player(conn: psycopg.Connection[Any], player_id: str, score: int) -> None:
    player_id = str(uuid.uuid5(uuid.NAMESPACE_DNS, player_id))
    with conn.cursor() as cur:
        cur.execute(
            "INSERT INTO players (id, era_score, resources) VALUES (%s, %s, %s::jsonb)",
            (player_id, score, json.dumps(STARTER)),
        )
    conn.commit()


def add_expansion_structure(conn: psycopg.Connection[Any], structure_id: str, player_id: str) -> None:
    structure_id = str(uuid.uuid5(uuid.NAMESPACE_DNS, structure_id))
    player_id = str(uuid.uuid5(uuid.NAMESPACE_DNS, player_id))
    with conn.cursor() as cur:
        cur.execute(
            "INSERT INTO structures (id, builder_id) VALUES (%s, %s)",
            (structure_id, player_id),
        )
        cur.execute(
            """
            INSERT INTO structure_shares (structure_id, player_id, wood)
            VALUES (%s, %s, 1)
            """,
            (structure_id, player_id),
        )
    conn.commit()


def read_state(conn: psycopg.Connection[Any], player_id: str) -> tuple[int, dict[str, int], list[int]]:
    player_id = str(uuid.uuid5(uuid.NAMESPACE_DNS, player_id))
    with conn.cursor() as cur:
        cur.execute("SELECT era_score, resources FROM players WHERE id = %s", (player_id,))
        score, resources = cur.fetchone()
        cur.execute(
            "SELECT era FROM player_era_rewards WHERE player_id = %s ORDER BY era",
            (player_id,),
        )
        claims = [row[0] for row in cur.fetchall()]
    return score, resources, claims


@unittest.skipUnless(os.environ.get("CIV_TEST_DATABASE_URL"), "CIV_TEST_DATABASE_URL not set")
class EraRewardTransactionTest(unittest.TestCase):
    def test_grant_multi_era_jump_commit_and_replay(self) -> None:
        with disposable_era_db() as conn:
            add_player(conn, "p-grant", 300)
            with conn.cursor() as cur:
                self.assertEqual([2, 3], grant_era_rewards(cur, str(uuid.uuid5(uuid.NAMESPACE_DNS, "p-grant"))))
            conn.commit()

            score, resources, claims = read_state(conn, "p-grant")
            self.assertEqual(300, score)
            self.assertEqual([2, 3], claims)
            self.assertEqual(
                {"food": 40, "wood": 50, "stone": 40, "science": 35},
                resources,
            )

            with conn.cursor() as cur:
                self.assertEqual([], grant_era_rewards(cur, str(uuid.uuid5(uuid.NAMESPACE_DNS, "p-grant"))))
            conn.commit()
            self.assertEqual((score, resources, claims), read_state(conn, "p-grant"))

    def test_grant_rollback_removes_claims_and_resources(self) -> None:
        with disposable_era_db() as conn:
            add_player(conn, "p-rollback", 300)
            with conn.cursor() as cur:
                self.assertEqual([2, 3], grant_era_rewards(cur, str(uuid.uuid5(uuid.NAMESPACE_DNS, "p-rollback"))))
            conn.rollback()

            self.assertEqual((300, STARTER, []), read_state(conn, "p-rollback"))

    def test_worker_score_and_rewards_commit_atomically_then_replay(self) -> None:
        with disposable_era_db() as conn:
            add_player(conn, "p-worker", 250)
            add_expansion_structure(conn, "s-worker", "p-worker")
            with conn.cursor() as cur:
                self.assertEqual([str(uuid.uuid5(uuid.NAMESPACE_DNS, "p-worker"))], award_expansion_era(cur, str(uuid.uuid5(uuid.NAMESPACE_DNS, "s-worker"))))
            conn.commit()

            expected = (
                300,
                {"food": 40, "wood": 50, "stone": 40, "science": 35},
                [2, 3],
            )
            self.assertEqual(expected, read_state(conn, "p-worker"))

            # A zero-score expansion replay must not duplicate either reward.
            with conn.cursor() as cur:
                award_expansion_era(cur, str(uuid.uuid5(uuid.NAMESPACE_DNS, "s-worker")), base_era=0)
            conn.commit()
            self.assertEqual(expected, read_state(conn, "p-worker"))

    def test_worker_rollback_reverts_score_and_rewards_together(self) -> None:
        with disposable_era_db() as conn:
            add_player(conn, "p-atomic", 250)
            add_expansion_structure(conn, "s-atomic", "p-atomic")
            with self.assertRaisesRegex(RuntimeError, "force expansion transaction rollback"):
                with conn.cursor() as cur:
                    award_expansion_era(cur, str(uuid.uuid5(uuid.NAMESPACE_DNS, "s-atomic")))
                    # Failure after the worker writes forces the caller to roll back.
                    raise RuntimeError("force expansion transaction rollback")
            conn.rollback()

            self.assertEqual((250, STARTER, []), read_state(conn, "p-atomic"))


if __name__ == "__main__":
    unittest.main()

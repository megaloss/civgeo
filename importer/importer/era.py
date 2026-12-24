"""Permanent one-time Era rewards shared by the frontier expansion worker."""

from __future__ import annotations

import json
from typing import Any, TYPE_CHECKING

if TYPE_CHECKING:
    import psycopg

PIONEER_ERA_THRESHOLD = 100
FOUNDER_ERA_THRESHOLD = 300
ERA_REWARDS = (
    (2, PIONEER_ERA_THRESHOLD, {"science": 10, "wood": 10, "stone": 10}),
    (3, FOUNDER_ERA_THRESHOLD, {"science": 25, "food": 20, "wood": 20, "stone": 20}),
)


def era_rewards_due(score: int, claimed: set[int]) -> list[tuple[int, dict[str, int]]]:
    """Return every unclaimed reward reached by a cumulative score, in era order."""
    return [(era, reward) for era, threshold, reward in ERA_REWARDS if score >= threshold and era not in claimed]


def grant_era_rewards(cur: "psycopg.Cursor[Any]", player_id: str) -> list[int]:
    """Claim due rewards in the caller's transaction; caller must hold the player row lock."""
    cur.execute("SELECT era_score, resources FROM players WHERE id = %s::uuid", (player_id,))
    row = cur.fetchone()
    if row is None:
        return []
    score, resources = row
    cur.execute("SELECT era FROM player_era_rewards WHERE player_id = %s::uuid", (player_id,))
    claimed = {claim[0] for claim in cur.fetchall()}

    granted: list[int] = []
    updated = dict(resources)
    for era, reward in era_rewards_due(score, claimed):
        cur.execute(
            """
            INSERT INTO player_era_rewards (player_id, era, reward)
            VALUES (%s::uuid, %s, %s::jsonb)
            ON CONFLICT (player_id, era) DO NOTHING
            RETURNING era
            """,
            (player_id, era, json.dumps(reward)),
        )
        if cur.fetchone() is None:
            continue
        for resource, amount in reward.items():
            updated[resource] = updated.get(resource, 0) + amount
        granted.append(era)

    if granted:
        cur.execute(
            "UPDATE players SET resources = %s::jsonb WHERE id = %s::uuid",
            (json.dumps(updated), player_id),
        )
    return granted

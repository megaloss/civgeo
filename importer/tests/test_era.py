import unittest

from importer.era import ERA_REWARDS, era_rewards_due


class EraRewardTest(unittest.TestCase):
    def test_thresholds_and_multi_era_jump(self) -> None:
        self.assertEqual([], era_rewards_due(99, set()))
        self.assertEqual([2], [era for era, _ in era_rewards_due(100, set())])
        self.assertEqual([2], [era for era, _ in era_rewards_due(299, set())])
        self.assertEqual([2, 3], [era for era, _ in era_rewards_due(300, set())])
        self.assertEqual([3], [era for era, _ in era_rewards_due(900, {2})])

    def test_permanent_claims_survive_score_reset(self) -> None:
        claimed = {2, 3}
        self.assertEqual([], era_rewards_due(0, claimed))
        self.assertEqual([], era_rewards_due(300, claimed))
        self.assertEqual([], era_rewards_due(900, claimed))

    def test_reward_values(self) -> None:
        due = dict(era_rewards_due(300, set()))
        self.assertEqual({"science": 10, "wood": 10, "stone": 10}, due[2])
        self.assertEqual({"science": 25, "food": 20, "wood": 20, "stone": 20}, due[3])
        self.assertEqual((2, 100), (ERA_REWARDS[0][0], ERA_REWARDS[0][1]))
        self.assertEqual((3, 300), (ERA_REWARDS[1][0], ERA_REWARDS[1][1]))


if __name__ == "__main__":
    unittest.main()

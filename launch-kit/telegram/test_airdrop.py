"""Tests for the Accord Telegram airdrop core — no token, no network needed.

Run:  python3 test_airdrop.py
(or:   .venv/bin/python -m pytest test_airdrop.py -v   if pytest is installed)
Uses a temp SQLite DB and mocks the faucet HTTP call.
"""
import os
import sys
import tempfile
import unittest
from unittest import mock

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from airdrop_core import AirdropStore, is_valid_address, request_faucet, TASKS  # noqa: E402

VALID = "accord1" + "a" * 32
VALID2 = "accord1" + "b" * 32


class TestAddressValidation(unittest.TestCase):
    def test_valid(self):
        self.assertTrue(is_valid_address(VALID))
        self.assertTrue(is_valid_address(VALID.upper()))  # normalised to lower

    def test_invalid(self):
        for bad in ["", "accord1abc", "0x1234", "accord2" + "a" * 32, "accord1" + "a" * 31,
                    "accord1" + "A" * 32 + "extra", "accord1" + "!" * 32]:
            self.assertFalse(is_valid_address(bad), bad)


class TestStore(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.store = AirdropStore(os.path.join(self.tmp.name, "test.db"))

    def tearDown(self):
        self.tmp.cleanup()

    def test_register_and_duplicate_address(self):
        ok, _ = self.store.register_address(111, "alice", VALID)
        self.assertTrue(ok)
        ok, msg = self.store.register_address(222, "bob", VALID)
        self.assertFalse(ok)
        self.assertIn("already registered", msg)
        # Same user can re-register their own address.
        ok, _ = self.store.register_address(111, "alice", VALID)
        self.assertTrue(ok)

    def test_tasks_gate_claim(self):
        self.store.register_address(111, "alice", VALID)
        ok, msg = self.store.claim(111)
        self.assertFalse(ok)
        self.assertIn("Finish these tasks", msg)
        for task, _ in TASKS:
            self.store.mark_task(111, task)
        ok, _ = self.store.claim(111)
        self.assertTrue(ok)
        self.store.record_claim_tx(111, 100, "tx-test-123")
        ok, msg = self.store.claim(111)
        self.assertFalse(ok)
        self.assertIn("already claimed", msg)

    def test_referral_bonus_and_high_reward_tier(self):
        # Inviter: register + finish all tasks.
        self.store.register_address(111, "alice", "accord1" + "a" * 32)
        for task, _ in TASKS:
            self.store.mark_task(111, task)
        self.assertEqual(self.store.reward_for(111), 100)
        # 5 friends register, get referred, finish tasks, claim.
        for i in range(5):
            uid = 200 + i
            self.store.register_address(uid, f"friend{i}", "accord1" + "b" * 31 + str(i))
            self.store.record_referral(111, uid)
            for task, _ in TASKS:
                self.store.mark_task(uid, task)
            ok, _ = self.store.claim(uid)
            self.assertTrue(ok)
            self.store.record_claim_tx(uid, 100, f"tx{i}")
        # 5 referrals x 50 = 250, plus high-reward bonus 500 (5+ refs, tasks done).
        self.assertEqual(self.store.reward_for(111), 100 + 250 + 500)
        # Self-referral is refused.
        ok, _ = self.store.record_referral(111, 111)
        self.assertFalse(ok)

    def test_paid_packs_after_free_max(self):
        self.store.register_address(111, "alice", "accord1" + "a" * 32)
        # Free max is 1,100 — after that, earning is paid, from $5.
        ok, msg, info = self.store.start_paid_purchase(111, "starter")
        self.assertTrue(ok)
        self.assertEqual(info["usd"], 5)
        self.assertEqual(info["acrd"], 1_000)
        self.assertEqual(self.store.launch_allocation(111), 0)
        # Unknown pack refused; bad tx hash refused.
        ok, _, _ = self.store.start_paid_purchase(111, "nope")
        self.assertFalse(ok)
        ok, _ = self.store.verify_paid_purchase(111, "starter", "notahash")
        self.assertFalse(ok)
        # Valid purchase credits the launch allocation.
        ok, msg = self.store.verify_paid_purchase(111, "starter", "0x" + "ab" * 32)
        self.assertTrue(ok)
        self.assertEqual(self.store.launch_allocation(111), 1_000)
        # Same tx hash cannot be used twice (no double-credit).
        ok, _ = self.store.verify_paid_purchase(111, "starter", "0x" + "ab" * 32)
        self.assertFalse(ok)
        self.assertEqual(self.store.launch_allocation(111), 1_000)

    def test_referral_uncapped_and_daily_login(self):
        # 12 referrals: 12 x 50 = 600, uncapped (no 10-referral limit).
        self.store.register_address(111, "alice", "accord1" + "a" * 32)
        for task, _ in TASKS:
            self.store.mark_task(111, task)
        for i in range(12):
            uid = 300 + i
            self.store.register_address(uid, f"friend{i}", "accord1" + "c" * 30 + f"{i:02d}")
            self.store.record_referral(111, uid)
            for task, _ in TASKS:
                self.store.mark_task(uid, task)
            ok, _ = self.store.claim(uid)
            self.assertTrue(ok)
            self.store.record_claim_tx(uid, 100, f"txr{i}")
        # 100 base + 12*50 referrals + 500 high-reward = 1,200.
        self.assertEqual(self.store.reward_for(111), 100 + 600 + 500)
        # Daily login: +10 once per day, second try same day refused.
        ok, msg = self.store.daily_login(111)
        self.assertTrue(ok)
        self.assertIn("+10", msg)
        ok, _ = self.store.daily_login(111)
        self.assertFalse(ok)
        self.assertEqual(self.store.daily_login_total(111), 10)

    def test_daily_cap(self):
        self.store.register_address(111, "alice", VALID)
        for task, _ in TASKS:
            self.store.mark_task(111, task)
        ok, _ = self.store.claim(111, daily_cap=0)
        self.assertFalse(ok)

    def test_stats(self):
        self.store.register_address(111, "alice", VALID)
        self.assertEqual(self.store.stats()["registered_users"], 1)


class TestFaucetClient(unittest.TestCase):
    def test_faucet_success_is_parsed(self):
        fake_resp = mock.MagicMock()
        fake_resp.read.return_value = b'{"tx_hash": "abc123", "status": "pending"}'
        fake_resp.__enter__.return_value = fake_resp
        with mock.patch("airdrop_core.urllib.request.urlopen", return_value=fake_resp):
            ok, tx, _ = request_faucet("http://127.0.0.1:8001", VALID, 100)
        self.assertTrue(ok)
        self.assertEqual(tx, "abc123")

    def test_faucet_down_returns_false_not_crash(self):
        with mock.patch("airdrop_core.urllib.request.urlopen", side_effect=ConnectionError("down")):
            ok, tx, msg = request_faucet("http://127.0.0.1:8001", VALID, 100)
        self.assertFalse(ok)
        self.assertIsNone(tx)
        self.assertIn("Could not reach", msg)


if __name__ == "__main__":
    unittest.main(verbosity=2)

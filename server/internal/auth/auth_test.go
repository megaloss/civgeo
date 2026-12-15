package auth

import "testing"

func TestPasswordAndTokenRoundtrip(t *testing.T) {
	hash, err := HashPassword("secret123")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if !CheckPassword(hash, "secret123") {
		t.Fatal("CheckPassword should succeed for matching password")
	}
	if CheckPassword(hash, "wrong") {
		t.Fatal("CheckPassword should fail for mismatched password")
	}

	const secret = "test_jwt_secret_minimum_32_characters"
	token, err := GenerateToken(secret, "p-123", "alice", "f-1")
	if err != nil {
		t.Fatalf("GenerateToken failed: %v", err)
	}

	claims, err := ParseToken(secret, token)
	if err != nil {
		t.Fatalf("ParseToken failed: %v", err)
	}
	if claims.PlayerID != "p-123" || claims.Username != "alice" || claims.FactionID != "f-1" {
		t.Fatalf("unexpected claims: %+v", claims)
	}

	if _, err := ParseToken("different_secret_minimum_32_characters", token); err == nil {
		t.Fatal("ParseToken should fail with wrong secret")
	}

	newHash, err := HashPassword("new_secret_456")
	if err != nil {
		t.Fatalf("HashPassword rotated failed: %v", err)
	}
	if CheckPassword(newHash, "secret123") || !CheckPassword(newHash, "new_secret_456") {
		t.Fatal("rotated password hash verification mismatch")
	}
}

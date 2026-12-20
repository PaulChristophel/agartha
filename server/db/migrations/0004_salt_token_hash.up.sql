-- Salt passwords used to be the session token itself, of which bcrypt hashed only the first 72
-- bytes. Agartha now sends a hash of the whole token, so stored hashes of old tokens can't match
-- any more and only weaken the sign-in. Everyone signs in to Salt again, as after signing out.
DO $$
BEGIN
	IF to_regclass('user_settings') IS NOT NULL THEN
		UPDATE user_settings SET token = '' WHERE token <> '';
	END IF;
END;
$$;

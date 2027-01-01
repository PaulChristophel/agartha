`agartha migrate` no longer hangs behind a connection pooler such as PgBouncer in transaction mode.
Its lock used to stay behind on a pooled server connection when a migration was interrupted, and kept
every later migration of the database waiting without a word, for as long as the pooler kept that
connection. A migration that waits now logs which session holds the lock, once a minute.

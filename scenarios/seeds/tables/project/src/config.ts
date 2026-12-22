export const config = {
  port: Number(process.env.PORT ?? 8080),
  databaseUrl: process.env.DATABASE_URL,
  logLevel: process.env.LOG_LEVEL ?? 'info',
  sessionTtlSeconds: Number(process.env.SESSION_TTL_SECONDS ?? 1209600),
}

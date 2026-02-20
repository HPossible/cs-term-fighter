import "dotenv/config";

import Fastify from "fastify";
import { Redis } from "ioredis";
import { Pool } from "pg";

const app = Fastify({ logger: true });

const port = Number.parseInt(process.env.PORT ?? "3001", 10);
const databaseUrl =
  process.env.DATABASE_URL ??
  "postgres://root:password@localhost:5432/cstermfighter?sslmode=disable";
const redisUrl = process.env.REDIS_URL ?? "redis://localhost:6379";

const pg = new Pool({ connectionString: databaseUrl });
const redis = new Redis(redisUrl, {
  lazyConnect: true,
  maxRetriesPerRequest: 1,
});

app.get("/health", async () => {
  let postgres = false;
  let redisOk = false;

  try {
    const result = await pg.query<{ ok: number }>("SELECT 1 AS ok");
    postgres = result.rows[0]?.ok === 1;
  } catch {
    postgres = false;
  }

  try {
    if (redis.status === "wait") {
      await redis.connect();
    }
    redisOk = (await redis.ping()) === "PONG";
  } catch {
    redisOk = false;
  }

  return {
    status: "ok",
    service: "backend",
    postgres,
    redis: redisOk,
  };
});

const start = async () => {
  try {
    await app.listen({ port, host: "0.0.0.0" });
  } catch (error) {
    app.log.error(error);
    process.exit(1);
  }
};

void start();

const shutdown = async () => {
  await app.close();
  await pg.end();
  await redis.quit();
  process.exit(0);
};

process.on("SIGINT", () => void shutdown());
process.on("SIGTERM", () => void shutdown());

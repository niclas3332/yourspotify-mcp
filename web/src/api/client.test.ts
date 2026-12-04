import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  ApiError,
  buildQuery,
  getPublicToken,
  request,
  setPublicToken,
  setUnauthorizedHandler,
} from "./client";
import { api } from "./endpoints";

function mockFetch(status: number, body?: unknown) {
  const fn = vi.fn(async (_url: string, _init?: RequestInit) => {
    const text = body === undefined ? "" : JSON.stringify(body);
    return new Response(status === 204 ? null : text, {
      status,
      headers: { "Content-Type": "application/json" },
    });
  });
  vi.stubGlobal("fetch", fn);
  return fn;
}

describe("buildQuery", () => {
  it("serialises like axios: dates as ISO, arrays as key[], skips null", () => {
    const q = buildQuery(
      {
        start: new Date("2026-12-01T00:00:00.000Z"),
        nb: 20,
        a: undefined,
        b: null,
        otherIds: ["x", "y"],
      },
      null,
    );
    expect(decodeURIComponent(q)).toBe(
      "?start=2026-12-01T00:00:00.000Z&nb=20&otherIds[]=x&otherIds[]=y",
    );
  });
  it("appends the public token", () => {
    expect(buildQuery({}, "tok")).toBe("?token=tok");
    expect(buildQuery({}, null)).toBe("");
    expect(buildQuery({ nb: 5 }, null, "u1")).toBe("?nb=5&viewAs=u1");
    expect(buildQuery({}, "tok", "u1")).toBe("?token=tok&viewAs=u1");
  });
});

describe("request", () => {
  beforeEach(() => setPublicToken(null));
  afterEach(() => {
    vi.unstubAllGlobals();
    setPublicToken(null);
  });

  it("sends credentials and the guest token on every request", async () => {
    const fetchMock = mockFetch(200, []);
    setPublicToken("abc");
    await api.topSongs(
      new Date("2026-01-01T00:00:00Z"),
      new Date("2026-01-02T00:00:00Z"),
      20,
      0,
    );
    const [url, init] = fetchMock.mock.calls[0]!;
    expect(url).toBe(
      "/api/spotify/top/songs?start=2026-01-01T00%3A00%3A00.000Z&end=2026-01-02T00%3A00%3A00.000Z&nb=20&offset=0&token=abc",
    );
    expect(init?.credentials).toBe("include");
    await api.play("t1");
    const [url2, init2] = fetchMock.mock.calls[1]!;
    expect(url2).toBe("/api/spotify/play?token=abc");
    expect(init2?.method).toBe("POST");
    expect(init2?.body).toBe('{"id":"t1"}');
  });

  it("keeps the token in sessionStorage", () => {
    setPublicToken("xyz");
    expect(sessionStorage.getItem("ys-public-token")).toBe("xyz");
    expect(getPublicToken()).toBe("xyz");
    setPublicToken(null);
    expect(sessionStorage.getItem("ys-public-token")).toBeNull();
  });

  it("maps error bodies to ApiError with code", async () => {
    mockFetch(404, { code: "NO_ACTIVE_DEVICE", message: "no device" });
    const err = await request("/spotify/play", {
      method: "POST",
      body: { id: "x" },
    }).catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect((err as ApiError).code).toBe("NO_ACTIVE_DEVICE");
    expect((err as ApiError).status).toBe(404);
  });

  it("401 calls the unauthorized handler and drops the guest token", async () => {
    mockFetch(401, { code: "NOT_LOGGED" });
    const handler = vi.fn();
    setUnauthorizedHandler(handler);
    setPublicToken("old");
    await expect(request("/me")).rejects.toBeInstanceOf(ApiError);
    expect(handler).toHaveBeenCalledOnce();
    expect(getPublicToken()).toBeNull();
  });

  it("204 resolves to undefined", async () => {
    mockFetch(204);
    await expect(api.logout()).resolves.toBeUndefined();
  });

  it("collaborative tops send otherIds[] like axios", async () => {
    const fetchMock = mockFetch(200, []);
    await api.collaborativeSongs(
      ["u2", "u3"],
      new Date(0),
      new Date(1000),
      "minima",
    );
    expect(decodeURIComponent(fetchMock.mock.calls[0]![0])).toContain(
      "otherIds[]=u2&otherIds[]=u3",
    );
  });
});

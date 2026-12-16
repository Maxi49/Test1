import { describe, expect, it, vi, beforeEach, afterEach } from "vitest";
import * as authApi from "@/api/auth";
import * as usersApi from "@/api/users";
import * as friendsApi from "@/api/friends";
import * as notesApi from "@/api/notes";
import {
  setStoredToken,
  setUnauthorizedHandler,
  ApiError,
} from "@/api/client";

describe("AirNotes API contract alignment with backend/SPEC.md", () => {
  const fetchMock = vi.fn();

  beforeEach(() => {
    vi.stubGlobal("fetch", fetchMock);
    setStoredToken("test-jwt-token");
    setUnauthorizedHandler(null);
    fetchMock.mockReset();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    setStoredToken(null);
    setUnauthorizedHandler(null);
  });

  function mockJsonResponse(body: unknown, status = 200) {
    return new Response(JSON.stringify(body), {
      status,
      headers: { "Content-Type": "application/json" },
    });
  }

  it("calls GET /api/users/me with Bearer token", async () => {
    fetchMock.mockResolvedValueOnce(
      mockJsonResponse({ id: "u1", username: "ana", is_self: true }),
    );
    await usersApi.getMe();

    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe("/api/users/me");
    expect((init.headers as Headers).get("Authorization")).toBe(
      "Bearer test-jwt-token",
    );
  });

  it("triggers unauthorized handler on 401 for protected routes, but NOT on /api/auth/login", async () => {
    const onUnauthorized = vi.fn();
    setUnauthorizedHandler(onUnauthorized);

    fetchMock.mockResolvedValueOnce(
      mockJsonResponse(
        { error: "invalid credentials", code: "INVALID_CREDENTIALS" },
        401,
      ),
    );
    await expect(
      authApi.login({ identifier: "ana", password: "wrong" }),
    ).rejects.toBeInstanceOf(ApiError);
    expect(onUnauthorized).not.toHaveBeenCalled();

    fetchMock.mockResolvedValueOnce(
      mockJsonResponse({ error: "unauthorized", code: "UNAUTHORIZED" }, 401),
    );
    await expect(usersApi.getMe()).rejects.toBeInstanceOf(ApiError);
    expect(onUnauthorized).toHaveBeenCalledTimes(1);
  });

  it("calls GET /api/notes/map with all 6 required query parameters", async () => {
    fetchMock.mockResolvedValueOnce(mockJsonResponse([]));
    await notesApi.listMapNotes(
      { minLat: -34.7, maxLat: -34.5, minLng: -58.5, maxLng: -58.3 },
      { latitude: -34.6037, longitude: -58.3816 },
    );

    const [url] = fetchMock.mock.calls[0];
    const parsed = new URL(url, "http://localhost");
    expect(parsed.pathname).toBe("/api/notes/map");
    expect(parsed.searchParams.get("min_lat")).toBe("-34.7");
    expect(parsed.searchParams.get("max_lat")).toBe("-34.5");
    expect(parsed.searchParams.get("min_lng")).toBe("-58.5");
    expect(parsed.searchParams.get("max_lng")).toBe("-58.3");
    expect(parsed.searchParams.get("user_lat")).toBe("-34.6037");
    expect(parsed.searchParams.get("user_lng")).toBe("-58.3816");
  });

  it("POST /api/notes sends multipart fields matching SPEC.md", async () => {
    fetchMock.mockResolvedValueOnce(mockJsonResponse({ id: "n1" }, 201));

    const inApp = new File(["cam"], "cam.jpg", { type: "image/jpeg" });
    const g1 = new File(["g1"], "g1.jpg", { type: "image/jpeg" });
    const g2 = new File(["g2"], "g2.jpg", { type: "image/jpeg" });
    const audio = new File(["aud"], "voice.webm", { type: "audio/webm" });

    await notesApi.createNote({
      title: "  Café secreto ",
      description: " Buen espresso ",
      latitude: -34.6037,
      longitude: -58.3816,
      visibility: "PUBLIC_ONSITE",
      isSneaky: true,
      inAppImage: inApp,
      galleryImages: [g1, g2],
      primaryImageIndex: 1,
      audio,
    });

    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe("/api/notes");
    expect(init.method).toBe("POST");
    const form = init.body as FormData;
    expect(form.get("title")).toBe("Café secreto");
    expect(form.get("description")).toBe("Buen espresso");
    expect(form.get("latitude")).toBe("-34.6037");
    expect(form.get("longitude")).toBe("-58.3816");
    expect(form.get("visibility")).toBe("PUBLIC_ONSITE");
    expect(form.get("is_sneaky")).toBe("true");
    expect(form.get("primary_image_index")).toBe("1");
    expect(form.getAll("in_app_image")).toHaveLength(1);
    expect(form.getAll("gallery_images")).toHaveLength(2);
    expect(form.get("audio")).toBeTruthy();
  });

  it("PUT /api/notes/:id NEVER sends latitude or longitude (immutable coordinates)", async () => {
    fetchMock.mockResolvedValueOnce(mockJsonResponse({ id: "n1" }, 200));

    await notesApi.updateNote("n1", {
      title: "Nuevo título",
      description: "Nueva descripción",
      visibility: "FRIENDS_ONLY",
      isSneaky: false,
      removeImageIds: ["img-1", "img-2"],
      primaryImageId: "img-3",
      removeAudio: true,
    });

    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe("/api/notes/n1");
    expect(init.method).toBe("PUT");
    const form = init.body as FormData;
    expect(form.has("latitude")).toBe(false);
    expect(form.has("longitude")).toBe(false);
    expect(form.get("title")).toBe("Nuevo título");
    expect(form.get("visibility")).toBe("FRIENDS_ONLY");
    expect(form.get("is_sneaky")).toBe("false");
    expect(form.getAll("remove_image_ids")).toEqual(["img-1", "img-2"]);
    expect(form.get("primary_image_id")).toBe("img-3");
    expect(form.get("remove_audio")).toBe("true");
  });

  it("PATCH /api/notes/:id/primary-image sends image_id JSON", async () => {
    fetchMock.mockResolvedValueOnce(mockJsonResponse({ id: "n1" }, 200));
    await notesApi.setPrimaryImage("n1", "img-9");

    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe("/api/notes/n1/primary-image");
    expect(init.method).toBe("PATCH");
    expect(JSON.parse(init.body)).toEqual({ image_id: "img-9" });
  });

  it("calls friend endpoints with exact SPEC.md paths and handles 204 No Content", async () => {
    fetchMock.mockResolvedValueOnce(new Response(null, { status: 204 }));
    await friendsApi.rejectFriendRequest("req-1");
    expect(fetchMock.mock.calls[0][0]).toBe("/api/friends/requests/req-1/reject");
    expect(fetchMock.mock.calls[0][1].method).toBe("POST");

    fetchMock.mockResolvedValueOnce(new Response(null, { status: 204 }));
    await friendsApi.removeFriend("u-2");
    expect(fetchMock.mock.calls[1][0]).toBe("/api/friends/u-2");
    expect(fetchMock.mock.calls[1][1].method).toBe("DELETE");
  });
});

import { describe, expect, it, vi, beforeEach, afterEach } from "vitest";
import { renderHook, waitFor } from "@testing-library/react";
import { useAuthorizedMediaUrl } from "@/hooks/useAuthorizedMediaUrl";
import { setStoredToken } from "@/api/client";

describe("useAuthorizedMediaUrl", () => {
  const fetchMock = vi.fn();
  const createObjectURLMock = vi.fn();
  const revokeObjectURLMock = vi.fn();

  beforeEach(() => {
    vi.stubGlobal("fetch", fetchMock);
    vi.stubGlobal("URL", {
      ...URL,
      createObjectURL: createObjectURLMock,
      revokeObjectURL: revokeObjectURLMock,
    });
    setStoredToken("secret-jwt");
    fetchMock.mockReset();
    createObjectURLMock.mockReset();
    revokeObjectURLMock.mockReset();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    setStoredToken(null);
  });

  it("fetches protected media with Bearer header and lat/lng, and revokes Object URL on unmount", async () => {
    const fakeBlob = new Blob(["img-bytes"], { type: "image/jpeg" });
    fetchMock.mockResolvedValueOnce({
      ok: true,
      status: 200,
      blob: async () => fakeBlob,
    });
    createObjectURLMock.mockReturnValueOnce("blob:airnotes/123");

    const { result, unmount } = renderHook(() =>
      useAuthorizedMediaUrl(
        "/api/notes/n1/images/i1",
        -34.6037,
        -58.3816,
      ),
    );

    await waitFor(() => expect(result.current.loading).toBe(false));

    expect(result.current.objectUrl).toBe("blob:airnotes/123");
    expect(result.current.error).toBeNull();
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/notes/n1/images/i1?lat=-34.6037&lng=-58.3816",
      expect.objectContaining({
        headers: { Authorization: "Bearer secret-jwt" },
      }),
    );

    unmount();
    expect(revokeObjectURLMock).toHaveBeenCalledWith("blob:airnotes/123");
  });

  it("does not call fetch when url is null or undefined", () => {
    const { result } = renderHook(() => useAuthorizedMediaUrl(null));
    expect(result.current.objectUrl).toBeNull();
    expect(result.current.loading).toBe(false);
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("does not re-fetch or revoke active Object URL on GPS coordinate jitter", async () => {
    const fakeBlob = new Blob(["audio-bytes"], { type: "audio/mp4" });
    fetchMock.mockResolvedValueOnce({
      ok: true,
      status: 200,
      blob: async () => fakeBlob,
    });
    createObjectURLMock.mockReturnValueOnce("blob:airnotes/audio-1");

    const { result, rerender, unmount } = renderHook(
      ({ lat, lng }) => useAuthorizedMediaUrl("/api/notes/n1/audio", lat, lng),
      { initialProps: { lat: -34.6037, lng: -58.3816 } },
    );

    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(result.current.objectUrl).toBe("blob:airnotes/audio-1");

    // Simulate live watchPosition GPS micro-drift
    rerender({ lat: -34.60372, lng: -58.38158 });
    rerender({ lat: -34.60375, lng: -58.38155 });

    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(revokeObjectURLMock).not.toHaveBeenCalled();
    expect(result.current.objectUrl).toBe("blob:airnotes/audio-1");

    unmount();
    expect(revokeObjectURLMock).toHaveBeenCalledWith("blob:airnotes/audio-1");
  });
});

import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { TCPStreamExplorer } from "./Connections";
import { useResource } from "../../hooks/useResource";
import type { Flow } from "../../types";

vi.mock("../../hooks/useResource", () => ({ useResource: vi.fn() }));

const flows = [
  { ID: "flow-a", Client: "client-a", Server: "server-a" },
  { ID: "flow-b", Client: "client-b", Server: "server-b" },
].map(
  ({ ID, Client, Server }) =>
    ({
      ID,
      Client,
      Server,
      Transport: "TCP",
      State: "OBSERVED",
      StateEvidence: "Fixture",
      Start: "",
      End: "",
      Directions: [
        { Retransmissions: 0 },
        { Retransmissions: 0 },
      ],
      Packets: 1,
      Bytes: 40,
      Resets: 0,
      Handshake: false,
      HandshakeMissing: true,
      WindowNegotiated: false,
      Protocols: ["TCP"],
    }) as unknown as Flow,
);

const mockedUseResource = vi.mocked(useResource);

function renderStream(id?: string) {
  return renderToStaticMarkup(
    <TCPStreamExplorer
      id={id}
      channel="primary"
      revision={0}
      onSelectStream={vi.fn()}
      onSelectConnection={vi.fn()}
    />,
  );
}

function selectedConversation(html: string) {
  const picker = html.match(/<select aria-label="TCP conversation">([\s\S]*?)<\/select>/)?.[1];
  const selectedOptions = picker?.match(/<option\b[^>]*\bselected=""[^>]*>/g) ?? [];
  expect(selectedOptions).toHaveLength(1);
  return selectedOptions[0];
}

function requestedStreams() {
  return mockedUseResource.mock.calls
    .map(([path]) => path)
    .filter((path) => path.includes("/stream?"));
}

describe("TCP stream deep-link selection", () => {
  beforeEach(() => {
    mockedUseResource.mockClear();
    mockedUseResource.mockImplementation((path) => {
      const value = path === "/flows" ? flows : [];
      return {
        value,
        error: "",
        busy: false,
        setValue: vi.fn(),
        refresh: vi.fn(),
      } as ReturnType<typeof useResource>;
    });
  });

  it("initializes the conversation picker from the URL ID", () => {
    const html = renderStream("flow-b");

    expect(selectedConversation(html)).toMatch(/\bvalue="flow-b"/);
    expect(requestedStreams()).toEqual(["/flows/flow-b/stream?policy=first"]);
    expect(html).toContain("<h2>Follow TCP stream</h2>");
  });

  it("shows an explicit unavailable state instead of selecting another flow", () => {
    const html = renderStream("expired-flow");

    expect(html).toContain("TCP conversation unavailable");
    expect(selectedConversation(html)).toMatch(/\bvalue=""/);
    expect(requestedStreams()).toEqual([]);
    expect(html).not.toContain("<h2>Follow TCP stream</h2>");
  });

  it("requires an explicit choice when the route has no conversation ID", () => {
    const html = renderStream();

    expect(html).toContain("Choose a TCP conversation");
    expect(selectedConversation(html)).toMatch(/\bvalue=""/);
    expect(requestedStreams()).toEqual([]);
    expect(html).not.toContain("<h2>Follow TCP stream</h2>");
  });
});

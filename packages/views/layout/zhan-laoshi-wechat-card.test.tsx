import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { ZhanLaoshiWechatCard } from "./zhan-laoshi-wechat-card";

vi.mock("../i18n", () => ({
  useT: () => ({
    t: (
      sel: (r: {
        sidebar: { zhan_wechat_card: Record<string, string> };
      }) => string,
    ) =>
      sel({
        sidebar: {
          zhan_wechat_card: {
            title: "Teacher Zhan's WeChat",
            description: "Tap to view the QR code.",
            dialog_title: "Teacher Zhan's WeChat Official Account",
            dialog_description:
              "Scan the QR code with WeChat to contact Teacher Zhan.",
            qr_alt: "QR code for contacting Teacher Zhan on WeChat",
            scan_hint: "Scan with WeChat to contact Teacher Zhan",
          },
        },
      }),
  }),
}));

describe("ZhanLaoshiWechatCard", () => {
  it("opens Teacher Zhan's QR code in a dialog", async () => {
    const user = userEvent.setup();
    render(<ZhanLaoshiWechatCard />);

    expect(
      screen.queryByRole("dialog", {
        name: "Teacher Zhan's WeChat Official Account",
      }),
    ).not.toBeInTheDocument();

    await user.click(
      screen.getByRole("button", { name: /teacher zhan's wechat/i }),
    );

    expect(
      screen.getByRole("dialog", {
        name: "Teacher Zhan's WeChat Official Account",
      }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("img", {
        name: "QR code for contacting Teacher Zhan on WeChat",
      }),
    ).toBeInTheDocument();
    expect(
      screen.getByText("Scan with WeChat to contact Teacher Zhan"),
    ).toBeInTheDocument();
  });
});

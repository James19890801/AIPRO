import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactElement, ReactNode } from "react";
import { I18nProvider } from "@multica/core/i18n/react";
import enCommon from "../locales/en/common.json";
import enAuth from "../locales/en/auth.json";
import enSettings from "../locales/en/settings.json";

const mockLoginWithPassword = vi.hoisted(() => vi.fn());
const mockActivatePasswordAccount = vi.hoisted(() => vi.fn());
const mockApiListWorkspaces = vi.hoisted(() => vi.fn());
const mockApiPasswordLogin = vi.hoisted(() => vi.fn());
const mockApiSetToken = vi.hoisted(() => vi.fn());
const mockApiGetMe = vi.hoisted(() => vi.fn());
const mockApiIssueCliToken = vi.hoisted(() => vi.fn());
const mockSetQueryData = vi.hoisted(() => vi.fn());

vi.mock("@tanstack/react-query", async () => {
  const actual = await vi.importActual<typeof import("@tanstack/react-query")>("@tanstack/react-query");
  return { ...actual, useQueryClient: () => ({ setQueryData: mockSetQueryData }) };
});

vi.mock("@multica/core/auth", () => ({
  useAuthStore: Object.assign(
    (selector?: (state: unknown) => unknown) => {
      const state = {
        loginWithPassword: mockLoginWithPassword,
        activatePasswordAccount: mockActivatePasswordAccount,
      };
      return selector ? selector(state) : state;
    },
    {
      getState: () => ({
        loginWithPassword: mockLoginWithPassword,
        activatePasswordAccount: mockActivatePasswordAccount,
      }),
    },
  ),
}));

vi.mock("@multica/core/api", () => ({
  api: {
    listWorkspaces: mockApiListWorkspaces,
    passwordLogin: mockApiPasswordLogin,
    setToken: mockApiSetToken,
    getMe: mockApiGetMe,
    issueCliToken: mockApiIssueCliToken,
    resendPasswordActivation: vi.fn(),
  },
}));

vi.mock("@multica/core/types", () => ({}));

import { LoginPage, validateCliCallback } from "./login-page";

const resources = {
  en: { common: enCommon, auth: enAuth, settings: enSettings },
};

function Wrapper({ children }: { children: ReactNode }) {
  return <I18nProvider locale="en" resources={resources}>{children}</I18nProvider>;
}

function renderPage(ui: ReactElement) {
  return render(ui, { wrapper: Wrapper });
}

describe("LoginPage", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockApiGetMe.mockRejectedValue(new Error("unauthorized"));
    localStorage.clear();
  });

  it("renders the AIPRO phone and password form", () => {
    renderPage(<LoginPage onSuccess={vi.fn()} />);
    expect(screen.getByText(/sign in to AIPRO/i)).toBeInTheDocument();
    expect(screen.getByLabelText("手机号")).toBeInTheDocument();
    expect(screen.getByLabelText("密码")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "登录" })).toBeDisabled();
  });

  it("logs in, seeds workspaces, and completes", async () => {
    const onSuccess = vi.fn();
    mockLoginWithPassword.mockResolvedValue({ id: "user-1" });
    mockApiListWorkspaces.mockResolvedValue([{ id: "workspace-1" }]);
    renderPage(<LoginPage onSuccess={onSuccess} />);

    const user = userEvent.setup();
    await user.type(screen.getByLabelText("手机号"), "13800138000");
    await user.type(screen.getByLabelText("密码"), "password123");
    await user.click(screen.getByRole("button", { name: "登录" }));

    await waitFor(() => expect(mockLoginWithPassword).toHaveBeenCalledWith("13800138000", "password123"));
    expect(mockSetQueryData).toHaveBeenCalled();
    expect(onSuccess).toHaveBeenCalled();
  });

  it("shows the backend login error", async () => {
    mockLoginWithPassword.mockRejectedValue(new Error("phone or password is incorrect"));
    renderPage(<LoginPage onSuccess={vi.fn()} />);

    const user = userEvent.setup();
    await user.type(screen.getByLabelText("手机号"), "13800138000");
    await user.type(screen.getByLabelText("密码"), "wrongpass");
    await user.click(screen.getByRole("button", { name: "登录" }));

    expect(await screen.findByText("phone or password is incorrect")).toBeInTheDocument();
  });

  it("requires one-time email activation before the first login", async () => {
    mockLoginWithPassword.mockRejectedValue(
      new Error("email verification required"),
    );
    mockActivatePasswordAccount.mockResolvedValue({ id: "user-1" });
    mockApiListWorkspaces.mockResolvedValue([{ id: "workspace-1" }]);
    renderPage(<LoginPage onSuccess={vi.fn()} />);

    const user = userEvent.setup();
    await user.type(screen.getByLabelText("手机号"), "13800138000");
    await user.type(screen.getByLabelText("密码"), "password123");
    await user.click(screen.getByRole("button", { name: "登录" }));

    expect(await screen.findByText("验证邮箱")).toBeInTheDocument();
    await user.type(screen.getByLabelText("邮箱验证码"), "123456");
    await user.click(screen.getByRole("button", { name: "验证并登录" }));

    await waitFor(() =>
      expect(mockActivatePasswordAccount).toHaveBeenCalledWith(
        "13800138000",
        "password123",
        "123456",
      ),
    );
  });
});

describe("validateCliCallback", () => {
  it("accepts localhost and private network callbacks", () => {
    expect(validateCliCallback("http://localhost:3000/callback")).toBe(true);
    expect(validateCliCallback("http://192.168.1.20:9000/callback")).toBe(true);
  });

  it("rejects public and non-http callbacks", () => {
    expect(validateCliCallback("https://example.com/callback")).toBe(false);
    expect(validateCliCallback("http://example.com/callback")).toBe(false);
  });
});

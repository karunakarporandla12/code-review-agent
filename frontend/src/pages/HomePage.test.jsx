import React from "react";
import { render, screen } from "@testing-library/react";
import "@testing-library/jest-dom";
import { MemoryRouter } from "react-router-dom";
import { useAuth } from "../auth/AuthContext";
import HomePage from "./HomePage";

jest.mock("../auth/AuthContext", () => ({
    useAuth: jest.fn(),
}));

describe("HomePage navigation for authenticated users", () => {
    it("replaces sign-in actions with dashboard links after login", () => {
        useAuth.mockReturnValue({
            user: { id: "user-1", name: "Zen User", role: "developer" },
            loading: false,
        });

        const { container } = render(
            <MemoryRouter>
                <HomePage />
            </MemoryRouter>
        );

        expect(screen.getAllByRole("link", { name: /dashboard/i }).length).toBeGreaterThan(0);
        expect(screen.queryByRole("link", { name: /sign in|get started/i })).not.toBeInTheDocument();
        expect(container.querySelector('a[href="/login"]')).not.toBeInTheDocument();
        expect(container.querySelector('a[href="/register"]')).not.toBeInTheDocument();
    });

    it("keeps sign-in and registration actions for guests", () => {
        useAuth.mockReturnValue({ user: null, loading: false });

        const { container } = render(
            <MemoryRouter>
                <HomePage />
            </MemoryRouter>
        );

        expect(screen.getAllByRole("link", { name: /sign in/i }).length).toBeGreaterThan(0);
        expect(screen.getAllByRole("link", { name: /get started/i }).length).toBeGreaterThan(0);
        expect(container.querySelector('a[href="/login"]')).toBeInTheDocument();
        expect(container.querySelector('a[href="/register"]')).toBeInTheDocument();
    });

    it("does not flash guest sign-in links while checking an existing session", () => {
        useAuth.mockReturnValue({ user: null, loading: true });

        const { container } = render(
            <MemoryRouter>
                <HomePage />
            </MemoryRouter>
        );

        expect(screen.queryByRole("link", { name: /sign in|get started/i })).not.toBeInTheDocument();
        expect(container.querySelector('a[href="/login"]')).not.toBeInTheDocument();
        expect(container.querySelector('a[href="/register"]')).not.toBeInTheDocument();
        expect(screen.getAllByRole("button", { name: "Loading workspace..." })).toHaveLength(2);
    });
});

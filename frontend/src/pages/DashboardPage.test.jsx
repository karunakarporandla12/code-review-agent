import React from "react";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import "@testing-library/jest-dom";
import { MemoryRouter } from "react-router-dom";
import api from "../api";
import DashboardPage from "./DashboardPage";

jest.mock("../api", () => ({
    __esModule: true,
    default: {
        get: jest.fn(),
        delete: jest.fn(),
    },
}));

describe("DashboardPage sections", () => {
    beforeEach(() => {
        api.get.mockImplementation((path) =>
            Promise.resolve({
                data: path.endsWith("/generated")
                    ? [
                          {
                              id: "generated-1",
                              projectName: "Existing generated app",
                              frontendTechnology: "react",
                              backendTechnology: "golang",
                              databaseTechnology: "postgresql",
                          },
                      ]
                    : [
                          {
                              id: "review-1",
                              name: "Existing review project",
                              description: "Source code project",
                              createdAt: "2026-10-01T00:00:00Z",
                          },
                      ],
            })
        );
        api.delete.mockResolvedValue({ data: { status: "deleted" } });
    });

    it("switches between review projects and generated projects", async () => {
        render(
            <MemoryRouter>
                <DashboardPage />
            </MemoryRouter>
        );

        expect(await screen.findByText("Existing review project")).toBeInTheDocument();
        expect(screen.queryByText("Saved Generated Apps")).not.toBeInTheDocument();

        fireEvent.click(screen.getByRole("button", { name: /Create Project/ }));

        expect(await screen.findByText("Saved Generated Apps")).toBeInTheDocument();
        expect(screen.getByText("Existing generated app")).toBeInTheDocument();
        expect(screen.queryByText("Your Projects")).not.toBeInTheDocument();

        fireEvent.click(screen.getByRole("button", { name: "Create New Project" }));
        expect(screen.getByRole("dialog", { name: /Generate Application From Requirements/ })).toBeInTheDocument();

        fireEvent.click(screen.getByRole("button", { name: /^Review/ }));

        expect(screen.getByText("Your Projects")).toBeInTheDocument();
        expect(screen.queryByText("Saved Generated Apps")).not.toBeInTheDocument();
        expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });

    it("lets a project owner delete a project after confirmation", async () => {
        api.get.mockImplementation((path) =>
            Promise.resolve({
                data: path.endsWith("/generated")
                    ? []
                    : [
                          {
                              id: "owned-project",
                              ownerId: "user-1",
                              canDelete: true,
                              name: "Project to delete",
                              description: "",
                              createdAt: "2026-10-01T00:00:00Z",
                          },
                      ],
            })
        );

        render(
            <MemoryRouter>
                <DashboardPage />
            </MemoryRouter>
        );

        fireEvent.click(await screen.findByRole("button", { name: "Delete Project to delete" }));

        const dialog = screen.getByRole("dialog", { name: "Delete project?" });
        expect(dialog).toHaveTextContent("Project to delete");
        expect(dialog).toHaveTextContent("This action cannot be undone.");
        expect(api.delete).not.toHaveBeenCalled();

        fireEvent.click(within(dialog).getByRole("button", { name: "Cancel" }));
        expect(screen.queryByRole("dialog", { name: "Delete project?" })).not.toBeInTheDocument();
        expect(api.delete).not.toHaveBeenCalled();

        fireEvent.click(screen.getByRole("button", { name: "Delete Project to delete" }));
        const confirmation = screen.getByRole("dialog", { name: "Delete project?" });
        fireEvent.click(within(confirmation).getByRole("button", { name: "Delete project" }));

        await waitFor(() => {
            expect(api.delete).toHaveBeenCalledWith("/api/projects/owned-project");
        });
        expect(await screen.findByText("Project and its saved files were deleted.")).toBeInTheDocument();
    });
});

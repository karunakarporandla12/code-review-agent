import React from "react";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import "@testing-library/jest-dom";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import api from "../api";
import ProjectPage from "./ProjectPage";

jest.mock("../api", () => ({
    __esModule: true,
    default: {
        get: jest.fn(),
        post: jest.fn(),
        delete: jest.fn(),
    },
}));

describe("ProjectPage repository sync", () => {
    beforeEach(() => {
        jest.clearAllMocks();
        api.get.mockImplementation((path) =>
            Promise.resolve({
                data: path.endsWith("/reviews")
                    ? []
                    : {
                          id: "project-1",
                          ownerId: "user-1",
                          name: "Review project",
                          description: "",
                          repositoryUrl: "https://github.com/example/project",
                          repositoryBranch: "main",
                          createdAt: "2026-10-01T00:00:00Z",
                      },
            })
        );
        api.post.mockResolvedValue({
            data: { branch: "feature/review-fixes", commit: "abc1234" },
        });
        api.delete.mockResolvedValue({ data: { status: "deleted" } });
    });

    it("asks for confirmation and pushes to a newly named branch", async () => {
        render(
            <MemoryRouter initialEntries={["/projects/project-1"]}>
                <Routes>
                    <Route path="/projects/:projectId" element={<ProjectPage />} />
                </Routes>
            </MemoryRouter>
        );

        expect(await screen.findByText("https://github.com/example/project")).toBeInTheDocument();
        fireEvent.click(screen.getByRole("button", { name: "Push changes" }));

        const dialog = screen.getByRole("dialog", { name: "Push project changes" });
        fireEvent.click(within(dialog).getByRole("radio", { name: /Create a new branch/ }));
        fireEvent.change(within(dialog).getByLabelText("New branch name"), {
            target: { value: "feature/review-fixes" },
        });
        fireEvent.click(within(dialog).getByRole("checkbox"));
        fireEvent.click(within(dialog).getByRole("button", { name: "Push changes" }));

        await waitFor(() => {
            expect(api.post).toHaveBeenCalledWith("/api/projects/project-1/repository/push", {
                branch: "feature/review-fixes",
                createBranch: true,
            });
        });
        expect(await screen.findByText(/Pushed commit abc1234 to feature\/review-fixes/)).toBeInTheDocument();
    });

    it("shows where uploaded review files were saved", async () => {
        const workspacePath = "projects/project-1/reviews/review-1/source";
        api.get.mockImplementation((path) =>
            Promise.resolve({
                data: path.endsWith("/reviews")
                    ? [
                          {
                              id: "review-1",
                              projectId: "project-1",
                              sourceType: "upload",
                              sourceName: "source.zip",
                              workspacePath,
                              status: "completed",
                              summary: "Scanned files",
                              filesScanned: 1,
                              criticalCount: 0,
                              highCount: 0,
                              mediumCount: 0,
                              lowCount: 0,
                              errorMessage: "",
                              createdAt: "2026-12-01T00:00:00Z",
                          },
                      ]
                    : {
                          id: "project-1",
                          ownerId: "user-1",
                          name: "Review project",
                          description: "",
                          createdAt: "2026-12-01T00:00:00Z",
                      },
            })
        );

        render(
            <MemoryRouter initialEntries={["/projects/project-1"]}>
                <Routes>
                    <Route path="/projects/:projectId" element={<ProjectPage />} />
                </Routes>
            </MemoryRouter>
        );

        expect(await screen.findByText(`Workspace: ${workspacePath}`)).toBeInTheDocument();
    });

    it("falls back to the project list when the individual project endpoint is unavailable", async () => {
        api.get.mockImplementation((path) => {
            if (path === "/api/projects/project-1") {
                return Promise.reject(new Error("not found"));
            }
            if (path === "/api/projects") {
                return Promise.resolve({
                    data: [
                        {
                            id: "project-1",
                            ownerId: "user-1",
                            description: "",
                            repositoryUrl: "https://github.com/example/fallback-project",
                            createdAt: "2026-12-01T00:00:00Z",
                        },
                    ],
                });
            }
            return Promise.resolve({ data: [] });
        });

        render(
            <MemoryRouter initialEntries={["/projects/project-1"]}>
                <Routes>
                    <Route path="/projects/:projectId" element={<ProjectPage />} />
                </Routes>
            </MemoryRouter>
        );

        expect(await screen.findByText("https://github.com/example/fallback-project")).toBeInTheDocument();
        expect(screen.queryByText("Unable to load project details.")).not.toBeInTheDocument();
    });

    it("deletes a review and its saved workspace after confirmation", async () => {
        const confirm = jest.spyOn(window, "confirm").mockReturnValue(true);
        api.get.mockImplementation((path) =>
            Promise.resolve({
                data: path.endsWith("/reviews")
                    ? [
                          {
                              id: "review-1",
                              projectId: "project-1",
                              sourceType: "upload",
                              sourceName: "source.zip",
                              canDelete: true,
                              status: "completed",
                              summary: "Scanned files",
                              filesScanned: 1,
                              criticalCount: 0,
                              highCount: 0,
                              mediumCount: 0,
                              lowCount: 0,
                              errorMessage: "",
                              createdAt: "2026-12-01T00:00:00Z",
                          },
                      ]
                    : {
                          id: "project-1",
                          ownerId: "user-1",
                          name: "Review project",
                          description: "",
                          createdAt: "2026-12-01T00:00:00Z",
                      },
            })
        );

        render(
            <MemoryRouter initialEntries={["/projects/project-1"]}>
                <Routes>
                    <Route path="/projects/:projectId" element={<ProjectPage />} />
                </Routes>
            </MemoryRouter>
        );

        fireEvent.click(await screen.findByRole("button", { name: "Delete review source.zip" }));

        await waitFor(() => {
            expect(confirm).toHaveBeenCalled();
            expect(api.delete).toHaveBeenCalledWith("/api/projects/project-1/reviews/review-1");
        });
        expect(screen.getByRole("link", { name: "Browse files" })).toHaveAttribute(
            "href",
            "/reviews/review-1#scanned-files"
        );
        expect(await screen.findByText("Review and its saved files were deleted.")).toBeInTheDocument();
        confirm.mockRestore();
    });
});

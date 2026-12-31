import React from "react";
import { render, screen } from "@testing-library/react";
import "@testing-library/jest-dom";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import api from "../api";
import ReviewPage from "./ReviewPage";

jest.mock("../api", () => ({
    __esModule: true,
    default: {
        get: jest.fn(),
    },
}));

describe("ReviewPage scanned source browser", () => {
    beforeEach(() => {
        jest.clearAllMocks();
        api.get.mockImplementation((path) => {
            if (path === "/api/reviews/review-1") {
                return Promise.resolve({
                    data: {
                        id: "review-1",
                        projectId: "project-1",
                        sourceType: "upload",
                        sourceName: "project.zip",
                        status: "completed",
                        summary: "Scanned 1 file.",
                        filesScanned: 1,
                        criticalCount: 0,
                        highCount: 0,
                        mediumCount: 0,
                        lowCount: 0,
                        errorMessage: "",
                        createdAt: "2026-12-01T00:00:00Z",
                    },
                });
            }
            if (path === "/api/reviews/review-1/findings") {
                return Promise.resolve({ data: [] });
            }
            if (path === "/api/reviews/review-1/files") {
                return Promise.resolve({
                    data: [
                        {
                            id: "file-1",
                            reviewId: "review-1",
                            filePath: "src/app.ts",
                            sizeBytes: 27,
                        },
                    ],
                });
            }
            if (path === "/api/reviews/review-1/files/file-1") {
                return Promise.resolve({ data: "export const result = 'saved';\n" });
            }
            return Promise.reject(new Error(`Unexpected API request: ${path}`));
        });
    });

    it("lists scanned files and loads the selected file contents", async () => {
        render(
            <MemoryRouter initialEntries={["/reviews/review-1"]}>
                <Routes>
                    <Route path="/reviews/:reviewId" element={<ReviewPage />} />
                </Routes>
            </MemoryRouter>
        );

        expect(await screen.findByRole("button", { name: /src\/app\.ts/ })).toBeInTheDocument();
        expect(await screen.findByText("export const result = 'saved';")).toBeInTheDocument();
    });

    it("shows a processing summary while the review is not complete", async () => {
        api.get.mockImplementation((path) => {
            if (path === "/api/reviews/review-1") {
                return Promise.resolve({
                    data: {
                        id: "review-1",
                        projectId: "project-1",
                        sourceType: "upload",
                        sourceName: "project.zip",
                        status: "running",
                        summary: "",
                        filesScanned: 0,
                        criticalCount: 0,
                        highCount: 0,
                        mediumCount: 0,
                        lowCount: 0,
                        errorMessage: "",
                        createdAt: "2026-12-01T00:00:00Z",
                    },
                });
            }
            return Promise.resolve({ data: [] });
        });

        render(
            <MemoryRouter initialEntries={["/reviews/review-1"]}>
                <Routes>
                    <Route path="/reviews/:reviewId" element={<ReviewPage />} />
                </Routes>
            </MemoryRouter>
        );

        expect(
            await screen.findByText(/Review is processing\. Results will appear automatically/)
        ).toBeInTheDocument();
        expect(screen.queryByText("Review completed successfully.")).not.toBeInTheDocument();
    });
});

import React from "react";
import {
    Badge,
    Button,
    Card,
    Col,
    Container,
    Row,
} from "react-bootstrap";
import { Link } from "react-router-dom";

import { useAuth } from "../auth/AuthContext";
import HomeNavbar from "../components/HomeNavbar";
import "./HomePage.css";

// const developmentStages = [
//     {
//         number: "01",
//         icon: "bi-lightbulb",
//         title: "Think",
//         description:
//             "Zen understands your idea, requirements, business goals, technical constraints, and expected user experience.",
//         color: "blue",
//     },
//     {
//         number: "02",
//         icon: "bi-code-slash",
//         title: "Build",
//         description:
//             "Generate structured, maintainable, and production-focused application code using your selected technology stack.",
//         color: "green",
//     },
//     {
//         number: "03",
//         icon: "bi-check2-circle",
//         title: "Test",
//         description:
//             "Validate generated code through automated tests, quality checks, edge-case analysis, and security scanning.",
//         color: "orange",
//     },
//     {
//         number: "04",
//         icon: "bi-file-earmark-code",
//         title: "Review",
//         description:
//             "Review architecture, source code, vulnerabilities, performance, maintainability, and implementation quality.",
//         color: "purple",
//     },
//     {
//         number: "05",
//         icon: "bi-rocket-takeoff",
//         title: "Deploy",
//         description:
//             "Prepare and deploy approved applications using containerized, cloud-ready, and automated delivery workflows.",
//         color: "pink",
//     },
//     {
  
//     number: "06",
//     icon: "bi-activity",
//     title: "Monitor",
//     description:
//         "Monitor the deployed application for runtime health, performance, errors, availability, logs, and production issues.",
//     color: "cyan",
// },
// ];
const developmentStages = [
  {
    number: "01",
    icon: "bi-cloud-upload",
    title: "Upload",
    description:
      "Upload a source file, project ZIP, Git repository, or pull request for analysis.",
    color: "blue",
  },
  {
    number: "02",
    icon: "bi-search",
    title: "Analyze",
    description:
      "Inspect project structure, dependencies, coding patterns, and implementation details.",
    color: "green",
  },
  {
    number: "03",
    icon: "bi-file-earmark-code",
    title: "Review",
    description:
      "Review code quality, architecture, maintainability, and best practices.",
    color: "orange",
  },
  {
    number: "04",
    icon: "bi-shield-check",
    title: "Security Scan",
    description:
      "Detect vulnerabilities, exposed secrets, insecure dependencies, and risky code patterns.",
    color: "purple",
  },
  {
    number: "05",
    icon: "bi-file-earmark-bar-graph",
    title: "Generate Report",
    description:
      "Create detailed review reports with findings, risk levels, and recommendations.",
    color: "pink",
  },
  {
    number: "06",
    icon: "bi-tools",
    title: "Improve",
    description:
      "Apply recommendations and improve code quality based on review feedback.",
    color: "cyan",
  },
];

// const capabilities = [
//     {
//         icon: "bi-chat-square-text",
//         title: "Requirement Understanding",
//         description:
//             "Transform natural-language ideas and project requirements into structured development plans.",
//         color: "blue",
//     },
//     {
//         icon: "bi-braces",
//         title: "Application Generation",
//         description:
//             "Generate frontend, backend, database, configuration, and deployment code from one centralized workspace.",
//         color: "green",
//     },
//     {
//         icon: "bi-bug",
//         title: "Automated Testing",
//         description:
//             "Detect functional defects, validation gaps, edge cases, failed scenarios, and regression risks.",
//         color: "orange",
//     },
//     {
//         icon: "bi-shield-check",
//         title: "Security Review",
//         description:
//             "Analyze authentication, authorization, exposed secrets, injection risks, and insecure implementation patterns.",
//         color: "purple",
//     },
//     {
//         icon: "bi-git",
//         title: "Repository Intelligence",
//         description:
//             "Connect authorized repositories and analyze project structure, source files, dependencies, and changes.",
//         color: "cyan",
//     },
//     {
//         icon: "bi-cloud-check",
//         title: "Deployment Readiness",
//         description:
//             "Prepare reviewed applications for Docker, Kubernetes, CI/CD, cloud, and production environments.",
//         color: "pink",
//     },
// ];

const capabilities = [
  {
    icon: "bi-file-zip",
    title: "ZIP Project Review",
    description:
      "Upload complete projects and receive detailed review results.",
    color: "blue",
  },
  {
    icon: "bi-github",
    title: "Repository Review",
    description:
      "Connect repositories and analyze source code, commits, and project structure.",
    color: "green",
  },
  {
    icon: "bi-braces",
    title: "Code Quality Analysis",
    description:
      "Identify code smells, duplicate code, maintainability issues, and bad practices.",
    color: "orange",
  },
  {
    icon: "bi-shield-lock",
    title: "Security Analysis",
    description:
      "Detect vulnerabilities, hardcoded secrets, injection risks, and misconfigurations.",
    color: "purple",
  },
  {
    icon: "bi-speedometer2",
    title: "Performance Review",
    description:
      "Highlight performance bottlenecks and optimization opportunities.",
    color: "cyan",
  },
  {
    icon: "bi-file-earmark-richtext",
    title: "Review Reports",
    description:
      "Generate structured reports with findings, severity levels, and recommendations.",
    color: "pink",
  },
];

// const securityFeatures = [
//     {
//         icon: "bi-lock",
//         title: "End-to-End Encryption",
//         description:
//             "Protect source code and project information while data moves between supported application services.",
//     },
//     {
//         icon: "bi-key",
//         title: "Secure Key Handling",
//         description:
//             "Keep encryption keys and sensitive configuration outside normal source-code workflows.",
//     },
//     {
//         icon: "bi-person-lock",
//         title: "Controlled Access",
//         description:
//             "Restrict projects, repositories, reports, and deployment operations to authorized users.",
//     },
//     {
//         icon: "bi-journal-check",
//         title: "Activity Visibility",
//         description:
//             "Maintain visibility into analysis, reviews, generated output, and important project operations.",
//     },
// ];

const securityFeatures = [
  {
    icon: "bi-lock",
    title: "Encrypted Uploads",
    description:
      "Source files and repositories remain protected during review operations.",
  },
  {
    icon: "bi-shield-check",
    title: "Secure Analysis",
    description:
      "Code scanning and analysis happen within controlled environments.",
  },
  {
    icon: "bi-person-lock",
    title: "Role-Based Access",
    description:
      "Only authorized users can access projects and review results.",
  },
  {
    icon: "bi-journal-check",
    title: "Audit Visibility",
    description:
      "Track upload activities, reviews, reports, and review history.",
  },
];

// const codeLines = [
//     {
//         line: "01",
//         content: "const project = await zen.understand(requirements);",
//         type: "normal",
//     },
//     {
//         line: "02",
//         content: "const source = await zen.build(project);",
//         type: "highlight",
//     },
//     {
//         line: "03",
//         content: "const tests = await zen.test(source);",
//         type: "normal",
//     },
//     {
//         line: "04",
//         content: "const review = await zen.review(source);",
//         type: "normal",
//     },
//     {
//         line: "05",
//         content: "await zen.deploy(review.approvedBuild);",
//         type: "success",
//     },
// ];

const codeLines = [
  {
    line: "01",
    content: "const project = await bouncer.upload(zipFile);",
    type: "normal",
  },
  {
    line: "02",
    content: "const analysis = await bouncer.analyze(project);",
    type: "highlight",
  },
  {
    line: "03",
    content: "const review = await bouncer.review(analysis);",
    type: "normal",
  },
  {
    line: "04",
    content: "const security = await bouncer.scan(review);",
    type: "normal",
  },
  {
    line: "05",
    content: "await bouncer.generateReport(security);",
    type: "success",
  },
];
const SecurityItem = ({ icon, title, description }) => {
    return (
        <div className="zen-security-item h-100">
            <div className="zen-security-item-icon">
                <i className={`bi ${icon}`}></i>
            </div>

            <div>
                <h5>{title}</h5>
                <p>{description}</p>
            </div>
        </div>
    );
};

const HomePage = () => {
    const { user, loading } = useAuth();
    const workspacePath = user ? "/dashboard" : "/register";
    const primaryActionLabel = user ? "Go to Dashboard" : "Start Building";

    return (
        <div className="zen-home-page">
            <HomeNavbar />

            <main>
                <section className="zen-hero">
                    <div className="zen-hero-grid"></div>
                    <div className="zen-orb zen-orb-one"></div>
                    <div className="zen-orb zen-orb-two"></div>
                    <div className="zen-orb zen-orb-three"></div>

                    <Container className="position-relative">
                        <Row className="align-items-center g-5">
                            <Col lg={6}>
                                <Badge className="zen-hero-badge">
                                    <span className="zen-badge-pulse"></span>
                                    AI Powered Code Review Agent
                                </Badge>

                                <div className="zen-brand-eyebrow">
                                    Intelligent Code Review Platform
                                </div>

                                <h1 className="zen-hero-title">
                                   Review smarter with Bouncer
                                    <span> Bouncer</span>
                                </h1>

                                <p className="zen-hero-subtitle">
                                    Analyze. Review. Secure. Improve.
                                </p>

                                <p className="zen-hero-description">
                                    Bouncer is an intelligent code review platform that analyzes repositories, reviews source code, detects security issues, evaluates quality, and generates actionable review reports.
                                </p>

                                <div className="zen-hero-actions">
                                    {loading ? (
                                        <Button
                                            size="lg"
                                            className="zen-primary-button"
                                            disabled
                                        >
                                            Loading workspace...
                                        </Button>
                                    ) : (
                                        <Button
                                            as={Link}
                                            to={workspacePath}
                                            size="lg"
                                            className="zen-primary-button"
                                        >
                                            {primaryActionLabel}
                                            <i className="bi bi-arrow-right ms-2"></i>
                                        </Button>
                                    )}

                                    <a
                                        href="#how-it-works"
                                        className="zen-secondary-button"
                                    >
                                        <i className="bi bi-play-circle me-2"></i>
                                        See How Bouncer Works
                                    </a>
                                </div>

                                <div className="zen-trust-row">
                                    <div>
                                        <i className="bi bi-lock-fill"></i>
                                        End-to-End Encrypted
                                    </div>

                                    <div>
                                        <i className="bi bi-shield-check"></i>
                                        Security Reviewed
                                    </div>

                                    <div>
                                        <i className="bi bi-rocket-takeoff"></i>
                                        Deployment Ready
                                    </div>
                                </div>
                            </Col>

                            <Col lg={6}>
                                <div className="zen-agent-visual">
                                    <div className="zen-agent-glow"></div>

                                    <div className="zen-agent-window">
                                        <div className="zen-window-header">
                                            <div className="zen-window-dots">
                                                <span></span>
                                                <span></span>
                                                <span></span>
                                            </div>

                                            <div className="zen-window-title">
                                                <i className="bi bi-stars"></i>
                                                Bouncer Review Engine
                                            </div>

                                            <Badge className="zen-live-badge">
                                                Active
                                            </Badge>
                                        </div>

                                        <div className="zen-agent-body">
                                            <div className="zen-agent-head">
                                                <div className="zen-agent-antenna">
                                                    <span></span>
                                                </div>

                                                <div className="zen-agent-face">
                                                    <div className="zen-eye"></div>
                                                    <div className="zen-eye"></div>
                                                </div>
                                            </div>

                                            <div className="zen-agent-name">
                                                BOUNCER
                                            </div>

                                            <p>
                                                Your AI powered code review assistant
                                            </p>

                                            <div className="zen-code-panel">
                                                {codeLines.map((codeLine) => (
                                                    <div
                                                        className={`zen-code-line ${codeLine.type}`}
                                                        key={codeLine.line}
                                                    >
                                                        <span>
                                                            {codeLine.line}
                                                        </span>

                                                        <code>
                                                            {codeLine.content}
                                                        </code>
                                                    </div>
                                                ))}
                                            </div>

                                            <div className="zen-agent-status">
                                                <div>
                                                    <i className="bi bi-check-circle-fill"></i>
                                                   Review Complete
                                                </div>

                                                <div>
                                                    <i className="bi bi-check-circle-fill"></i>
                                                    Quality Checked
                                                </div>

                                                <div>
                                                    <i className="bi bi-check-circle-fill"></i>
                                                    Security Checked
                                                </div>

                                                <div>
                                                    <i className="bi bi-check-circle-fill"></i>
                                                   Report Generated
                                                </div>
                                            </div>
                                        </div>
                                    </div>

                                    <div className="zen-floating-card zen-floating-idea">
                                        <i className="bi bi-lightbulb"></i>

                                        <div>
                                            <span>From</span>
                                            <strong>Idea</strong>
                                        </div>
                                    </div>

                                    <div className="zen-floating-card zen-floating-deploy">
                                        <i className="bi bi-rocket-takeoff"></i>

                                        <div>
                                            <span>Ready for</span>
                                            <strong>Deployment</strong>
                                        </div>
                                    </div>

                                    <div className="zen-encryption-chip">
                                        <i className="bi bi-lock-fill"></i>

                                        <div>
                                            <strong>Encrypted</strong>
                                            <span>Secure processing</span>
                                        </div>
                                    </div>
                                </div>
                            </Col>
                        </Row>
                    </Container>
                </section>

                {/* <section
                    id="how-it-works"
                    className="zen-workflow-section"
                >
                    <Container>
                        <div className="zen-section-heading">
                            <span className="zen-section-label">
                                INTELLIGENCE IN ACTION
                            </span>

                            <h2>
                                One intelligent agent.
                                <br />
                                Your complete development lifecycle.
                            </h2>

                            <p>
                                Zen connects every important development
                                stage into one clear workflow, from
                                understanding the original idea to preparing
                                the application for deployment.
                            </p>
                        </div>

                        <div className="zen-workflow-container">
                            <div className="zen-workflow-line"></div>

                            <Row className="g-4">
                                {developmentStages.map((stage) => (
                                    <Col
                                        sm={12}
                                        md={6}
                                        lg
                                        key={stage.number}
                                    >
                                        <div className="zen-workflow-card h-100">
                                            <div className="zen-stage-number">
                                                {stage.number}
                                            </div>

                                            <div
                                                className={`zen-stage-icon ${stage.color}`}
                                            >
                                                <i
                                                    className={`bi ${stage.icon}`}
                                                ></i>
                                            </div>

                                            <h4>{stage.title}</h4>

                                            <p>
                                                {stage.description}
                                            </p>
                                        </div>
                                    </Col>
                                ))}
                            </Row>
                        </div>
                    </Container>
                </section> */}

                <section
    id="how-it-works"
    className="zen-workflow-section"
>
    <Container>
        <div className="zen-section-heading">
            <span className="zen-section-label">
                INTELLIGENCE IN ACTION
            </span>

            <h2>
                One intelligent agent.
                <br />
                Your complete development lifecycle.
            </h2>

            <p>
                Bouncer connects every important development stage
                into one clear workflow, from understanding the
                original idea to building, testing, reviewing,
                deploying, and completing the final review.
            </p>
        </div>

        <div className="zen-workflow-container">
            <div className="zen-workflow-line"></div>

            <Row className="g-4">
                {developmentStages.map((stage) => (
                    <Col
                        sm={12}
                        md={6}
                        lg={4}
                        key={stage.number}
                    >
                        <div className="zen-workflow-card h-100">
                            <div className="zen-stage-number">
                                {stage.number}
                            </div>

                            <div
                                className={`zen-stage-icon ${stage.color}`}
                            >
                                <i
                                    className={`bi ${stage.icon}`}
                                ></i>
                            </div>

                            <h4>
                                {stage.title}
                            </h4>

                            <p>
                                {stage.description}
                            </p>
                        </div>
                    </Col>
                ))}
            </Row>
        </div>
    </Container>
</section>

                <section
                    id="capabilities"
                    className="zen-capabilities-section"
                >
                    <Container>
                        <div className="zen-section-heading">
                            <span className="zen-section-label">
                                MORE THAN A CODE REVIEW TOOL
                            </span>

                            <h2>
                                Everything needed to build smarter software
                            </h2>

                            <p>
                                Move from requirements to working application
                                code while keeping testing, security, review,
                                quality, and deployment readiness connected.
                            </p>
                        </div>

                        <Row className="g-4">
                            {capabilities.map((capability) => (
                                <Col
                                    sm={12}
                                    md={6}
                                    lg={4}
                                    key={capability.title}
                                >
                                    <Card className="zen-capability-card h-100">
                                        <Card.Body>
                                            <div
                                                className={`zen-capability-icon ${capability.color}`}
                                            >
                                                <i
                                                    className={`bi ${capability.icon}`}
                                                ></i>
                                            </div>

                                            <Card.Title>
                                                {capability.title}
                                            </Card.Title>

                                            <Card.Text>
                                                {capability.description}
                                            </Card.Text>

                                            <div className="zen-card-link">
                                                Explore capability
                                                <i className="bi bi-arrow-right"></i>
                                            </div>
                                        </Card.Body>
                                    </Card>
                                </Col>
                            ))}
                        </Row>
                    </Container>
                </section>

                <section
                    id="security"
                    className="zen-encryption-section"
                >
                    <Container>
                        <Row className="align-items-center g-5">
                            <Col lg={6}>
                                <div className="zen-encryption-visual">
                                    <div className="zen-encryption-ring ring-one"></div>

                                    <div className="zen-encryption-ring ring-two"></div>

                                    <div className="zen-encryption-ring ring-three"></div>

                                    <div className="zen-encryption-core">
                                        <i className="bi bi-shield-lock-fill"></i>

                                        <strong>
                                            Encrypted
                                        </strong>

                                        <span>
                                            Protected workflow
                                        </span>
                                    </div>

                                    <div className="zen-secure-node node-code">
                                        <i className="bi bi-code-square"></i>
                                        Source Code
                                    </div>

                                    <div className="zen-secure-node node-repository">
                                        <i className="bi bi-git"></i>
                                        Repository
                                    </div>

                                    <div className="zen-secure-node node-report">
                                        <i className="bi bi-file-earmark-lock"></i>
                                        Review Report
                                    </div>

                                    <div className="zen-secure-node node-deployment">
                                        <i className="bi bi-cloud-lock"></i>
                                        Deployment
                                    </div>
                                </div>
                            </Col>

                            <Col lg={6}>
                                <span className="zen-section-label">
                                    SECURITY ACROSS THE WORKFLOW
                                </span>

                                <h2 className="zen-encryption-title">
                                    Your code remains protected throughout
                                    the development lifecycle
                                </h2>

                                <p className="zen-encryption-description">
                                    Bouncer places encryption, access control,
                                    secure key management, and activity
                                    visibility around important development
                                    operations.
                                </p>

                                <Row className="g-3 mt-4">
                                    {securityFeatures.map((feature) => (
                                        <Col
                                            md={6}
                                            key={feature.title}
                                        >
                                            <SecurityItem
                                                icon={feature.icon}
                                                title={feature.title}
                                                description={feature.description}
                                            />
                                        </Col>
                                    ))}
                                </Row>

                                <div className="zen-security-summary">
                                    <div className="zen-security-summary-icon">
                                        <i className="bi bi-shield-check"></i>
                                    </div>

                                    <div>
                                        <strong>
                                            Secure by design
                                        </strong>

                                        <p>
                                            Security controls are integrated
                                            into code generation, analysis,
                                            review, and deployment preparation.
                                        </p>
                                    </div>
                                </div>
                            </Col>
                        </Row>
                    </Container>
                </section>

                <section className="zen-cta-section">
                    <Container>
                        <div className="zen-cta-card">
                            <div className="zen-cta-grid"></div>

                            <div className="zen-cta-orb zen-cta-orb-one"></div>

                            <div className="zen-cta-orb zen-cta-orb-two"></div>

                            <div className="zen-cta-content">
                                <Badge className="zen-cta-badge">
                                    <i className="bi bi-stars me-2"></i>
                                    BUILD WITH BOUNCER
                                </Badge>

                                <h2>
                                    Upload your code and receive
                                    professional review insights
                                </h2>

                                <p>
                                    Upload projects, repositories, or source files and let Bouncer analyze quality, security, maintainability, and performance automatically.
                                </p>

                                <div className="zen-cta-actions">
                                    {loading ? (
                                        <Button
                                            size="lg"
                                            variant="light"
                                            className="zen-cta-primary-button"
                                            disabled
                                        >
                                            Loading workspace...
                                        </Button>
                                    ) : (
                                        <Button
                                            as={Link}
                                            to={workspacePath}
                                            size="lg"
                                            variant="light"
                                            className="zen-cta-primary-button"
                                        >
                                            {user ? "Open Dashboard" : "Start Building"}
                                            <i className="bi bi-arrow-right ms-2"></i>
                                        </Button>
                                    )}

                                    {!loading && !user && (
                                        <Button
                                            as={Link}
                                            to="/login"
                                            size="lg"
                                            variant="outline-light"
                                            className="zen-cta-secondary-button"
                                        >
                                            Sign In
                                        </Button>
                                    )}
                                </div>

                                <div className="zen-cta-trust">
                                    <span>
                                        <i className="bi bi-lock-fill"></i>
                                        Encrypted Workflow
                                    </span>

                                    <span>
                                        <i className="bi bi-check-circle-fill"></i>
                                        Reviewed Output
                                    </span>

                                    <span>
                                        <i className="bi bi-cloud-check-fill"></i>
                                        Deployment Ready
                                    </span>
                                </div>
                            </div>
                        </div>
                    </Container>
                </section>
            </main>

            <footer className="zen-footer">
                <Container>
                    <Row className="align-items-center gy-4">
                        <Col lg={5}>
                            <Link
                                to="/"
                                className="zen-footer-brand"
                            >
                                <div className="zen-footer-brand-icon">
                                    <i className="bi bi-stars"></i>
                                </div>

                                <div>
                                    <div className="zen-footer-brand-title">
                                        Bouncer
                                    </div>

                                    <div className="zen-footer-brand-subtitle">
                                        Super Intelligent Development Agent
                                    </div>
                                </div>
                            </Link>
                        </Col>

                        <Col lg={7}>
                            <div className="zen-footer-links">
                                <a href="/#how-it-works">
                                    How It Works
                                </a>

                                <a href="/#capabilities">
                                    Capabilities
                                </a>

                                <a href="/#security">
                                    Security
                                </a>

                                {!loading && (
                                    <Link to={user ? "/dashboard" : "/login"}>
                                        {user ? "Dashboard" : "Sign In"}
                                    </Link>
                                )}

                                {!loading && !user && (
                                    <Link to="/register">
                                        Get Started
                                    </Link>
                                )}
                            </div>
                        </Col>
                    </Row>

                    <div className="zen-footer-divider"></div>

                    <div className="zen-footer-bottom">
                        <span>
                            © {new Date().getFullYear()} Bouncer. All rights reserved.
                        </span>

                        <div className="zen-footer-status">
                            <span className="zen-status-dot"></span>
                            System Operational
                        </div>
                    </div>
                </Container>
            </footer>
        </div>
    );
};

export default HomePage;
import { render, screen } from "@testing-library/react";
import { App } from "./App";

describe("App", () => {
  it("uygulama adini gosterir", () => {
    render(<App />);
    expect(screen.getByText("kyr-analyzer")).toBeInTheDocument();
  });
});

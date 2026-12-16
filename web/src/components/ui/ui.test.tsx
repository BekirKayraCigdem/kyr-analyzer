import { useState } from "react";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Badge } from "./badge";
import { Button } from "./button";
import { ErrorState, EmptyState, LoadingState } from "./states";
import { Dialog, DialogContent, DialogDescription, DialogTitle, DialogTrigger } from "./dialog";
import { Sheet, SheetContent, SheetDescription, SheetTitle, SheetTrigger } from "./sheet";
import { Command, CommandInput, CommandItem, CommandList } from "./command";

describe("ui primitives", () => {
  it("Button renders variants", () => {
    render(
      <>
        <Button>Birincil</Button>
        <Button variant="destructive">Sil</Button>
        <Button variant="outline" size="sm">Çerçeve</Button>
      </>,
    );
    expect(screen.getByRole("button", { name: "Birincil" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Sil" }).className).toMatch(/danger/);
    expect(screen.getByRole("button", { name: "Çerçeve" }).className).toMatch(/border/);
  });

  it("birincil Button kontrastlı dolgu belirtecini kullanır; Badge metin belirteçlerini", () => {
    render(
      <>
        <Button>Birincil</Button>
        <Badge variant="success">ok</Badge>
        <Badge variant="danger">hata</Badge>
      </>,
    );
    expect(screen.getByRole("button", { name: "Birincil" }).className).toMatch(/\bbg-accent-strong\b/);
    expect(screen.getByText("ok").className).toMatch(/\btext-success-text\b/);
    expect(screen.getByText("hata").className).toMatch(/\btext-danger-text\b/);
  });

  it("ErrorState calls onRetry", () => {
    const onRetry = vi.fn();
    render(<ErrorState message="Yüklenemedi" onRetry={onRetry} />);
    expect(screen.getByRole("alert")).toHaveTextContent("Yüklenemedi");
    fireEvent.click(screen.getByRole("button", { name: "Tekrar dene" }));
    expect(onRetry).toHaveBeenCalledTimes(1);
  });

  it("Empty and Loading states render", () => {
    render(
      <>
        <EmptyState title="Boş" body="Neden boş" action={<button>Ekle</button>} />
        <LoadingState />
      </>,
    );
    expect(screen.getByText("Boş")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Ekle" })).toBeInTheDocument();
    expect(screen.getByRole("status")).toBeInTheDocument();
  });

  it("Dialog closes on Esc and returns focus to the trigger", async () => {
    render(
      <Dialog>
        <DialogTrigger asChild>
          <button>Aç</button>
        </DialogTrigger>
        <DialogContent>
          <DialogTitle>Başlık</DialogTitle>
          <DialogDescription>Açıklama</DialogDescription>
        </DialogContent>
      </Dialog>,
    );
    const trigger = screen.getByRole("button", { name: "Aç" });
    trigger.focus(); // fireEvent.click odaklamaz; gerçek tıklama odaklar
    fireEvent.click(trigger);
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });
    expect(screen.queryByRole("dialog")).toBeNull();
    await waitFor(() => expect(trigger).toHaveFocus());
  });

  it("Sheet closes on Esc", () => {
    render(
      <Sheet>
        <SheetTrigger asChild>
          <button>Çekmece</button>
        </SheetTrigger>
        <SheetContent>
          <SheetTitle>Detay</SheetTitle>
          <SheetDescription>Cihaz</SheetDescription>
        </SheetContent>
      </Sheet>,
    );
    fireEvent.click(screen.getByRole("button", { name: "Çekmece" }));
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("Command palette filters items", () => {
    function P() {
      const [q, setQ] = useState("");
      return (
        <Command>
          <CommandInput value={q} onValueChange={setQ} placeholder="Ara" />
          <CommandList>
            <CommandItem>Cihazlar</CommandItem>
            <CommandItem>Loglar</CommandItem>
          </CommandList>
        </Command>
      );
    }
    render(<P />);
    expect(screen.getAllByRole("option")).toHaveLength(2);
    fireEvent.change(screen.getByPlaceholderText("Ara"), { target: { value: "cih" } });
    expect(screen.getAllByRole("option")).toHaveLength(1);
    expect(screen.getByText("Cihazlar")).toBeInTheDocument();
  });
});

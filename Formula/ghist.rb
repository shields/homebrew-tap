# Copyright © 2026 Michael Shields
# SPDX-License-Identifier: Apache-2.0

class Ghist < Formula
  desc "Opinionated git log replacement with a Unicode graph"
  homepage "https://msrl.dev/ghist"
  url "https://github.com/shields/ghist/archive/refs/tags/v0.20261230.1.tar.gz"
  sha256 "5dff95ab3150455e2f7c27f2932cbe541151bbfd507b16bdc790e2893647cd56"
  license "Apache-2.0"

  bottle do
    root_url "https://github.com/shields/homebrew-tap/releases/download/ghist-0.20261230.1"
    sha256 cellar: :any_skip_relocation, arm64_sequoia: "ec87c60363b66c19478ed22b3f9bd60d7ed4194e4987a3810e413b4f81373584"
    sha256 cellar: :any,                 arm64_linux:   "84cacb75897c7ef0746d84f71053b6607dc41799a3862c474d4a82a53deb5ab4"
    sha256 cellar: :any,                 x86_64_linux:  "d8480b3074589410cae02bf7f45806d5bc85a04ebc747ae3600f551e3d747c28"
  end

  depends_on "rust" => :build
  uses_from_macos "git"

  def install
    ENV["GHIST_BUILD_VERSION"] = "#{version} (002b83b5611ba6dfc7ea060c137d5700bb6eb844)"
    system "cargo", "install", *std_cargo_args
    generate_completions_from_executable(bin/"ghist", "--completions", shells: [:bash, :zsh])
  end

  test do
    assert_equal "#{version} (002b83b5611ba6dfc7ea060c137d5700bb6eb844)", shell_output("#{bin}/ghist --version").strip
    assert_match "#compdef ghist", (zsh_completion/"_ghist").read
    assert_match "ghist", (bash_completion/"ghist").read

    ENV["GIT_AUTHOR_NAME"] = ENV["GIT_COMMITTER_NAME"] = "Test Author"
    ENV["GIT_AUTHOR_EMAIL"] = ENV["GIT_COMMITTER_EMAIL"] = "test@example.com"
    ENV["GIT_AUTHOR_DATE"] = ENV["GIT_COMMITTER_DATE"] = "2026-01-02T03:04:05+0000"
    system "git", "init", "--initial-branch=main"
    (testpath/"a.txt").write "hello\n"
    system "git", "add", "a.txt"
    system "git", "commit", "--message=first commit"

    log = shell_output("#{bin}/ghist --stat")
    assert_match "(HEAD -> main)", log
    assert_match(/Author:\s+Test Author <test@example\.com>/, log)
    assert_match(/AuthorDate:\s+2026-01-02 03:04:05 \+0000/, log)
    assert_match "first commit", log
    assert_match "a.txt", log
  end
end

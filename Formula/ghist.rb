# Copyright © 2026 Michael Shields
# SPDX-License-Identifier: Apache-2.0

class Ghist < Formula
  desc "Opinionated git log replacement with a Unicode graph"
  homepage "https://msrl.dev/ghist"
  url "https://github.com/shields/ghist/archive/refs/tags/v0.20261231.1.tar.gz"
  sha256 "7fe9b47c414e445f6b43255f3e40e6a0410f73846538d5f94850072ce45229be"
  license "Apache-2.0"

  bottle do
    root_url "https://github.com/shields/homebrew-tap/releases/download/ghist-0.20261231.1"
    sha256 cellar: :any_skip_relocation, arm64_sequoia: "bd5c1fd4ce0f1e17274df5f89952a488e8e2dee75129c820b29a76b6db1ec9df"
    sha256 cellar: :any,                 arm64_linux:   "8d1db950d22df2ff0a21fc0da18c820534229ed6ec8a21e1e8d5c2e928cf2349"
    sha256 cellar: :any,                 x86_64_linux:  "1348bd72d022e8bc3aadc9eb6a160dc476a25a284fcd21cd8a91db86156569ab"
  end

  depends_on "rust" => :build
  uses_from_macos "git"

  def install
    ENV["GHIST_BUILD_VERSION"] = "#{version} (1de0b466ef81015fb6caea582afd7e9223e52917)"
    system "cargo", "install", *std_cargo_args
    generate_completions_from_executable(bin/"ghist", "--completions", shells: [:bash, :zsh])
  end

  test do
    assert_equal "#{version} (1de0b466ef81015fb6caea582afd7e9223e52917)", shell_output("#{bin}/ghist --version").strip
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

# Copyright © 2026 Michael Shields
# SPDX-License-Identifier: Apache-2.0

class Ghist < Formula
  desc "Opinionated git log replacement with a Unicode graph"
  homepage "https://msrl.dev/ghist"
  url "https://github.com/shields/ghist/archive/refs/tags/v0.20261219.1.tar.gz"
  sha256 "66f73bb29c2e3f6cfdc80acf764b5ef2f08afaac71585c440e4389098a2ebb51"
  license "Apache-2.0"

  bottle do
    root_url "https://github.com/shields/homebrew-tap/releases/download/ghist-0.20261219.1"
    sha256 cellar: :any_skip_relocation, arm64_sequoia: "89b24e121f7fb04ffb2181fa4480c950a0e9fe4aa80dd9b23fa24c7a280e15b1"
    sha256 cellar: :any,                 arm64_linux:   "f253379d9bf3cfbeb8784840a0c27953a6fa401815aabab13c967b7cfba1cd1d"
    sha256 cellar: :any,                 x86_64_linux:  "cb82ecf96272a1d87802970516849dbf53fbbab577f4b42912dc9d951690b4ca"
  end

  depends_on "rust" => :build
  uses_from_macos "git"

  def install
    ENV["GHIST_BUILD_VERSION"] = "#{version} (39bd1a81a9a98d823b11e4d6470d245369f45f57)"
    system "cargo", "install", *std_cargo_args
    generate_completions_from_executable(bin/"ghist", "--completions", shells: [:bash, :zsh])
  end

  test do
    assert_equal "#{version} (39bd1a81a9a98d823b11e4d6470d245369f45f57)", shell_output("#{bin}/ghist --version").strip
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

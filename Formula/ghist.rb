# Copyright © 2026 Michael Shields
# SPDX-License-Identifier: Apache-2.0

class Ghist < Formula
  desc "Opinionated git log replacement with a Unicode graph"
  homepage "https://msrl.dev/ghist"
  url "https://github.com/shields/ghist/archive/refs/tags/v0.20261229.1.tar.gz"
  sha256 "41b3ba154cdeee17b0c4fc810e01a3b50866979aeedf1d97011f72f63558f959"
  license "Apache-2.0"

  bottle do
    root_url "https://github.com/shields/homebrew-tap/releases/download/ghist-0.20261229.1"
    sha256 cellar: :any_skip_relocation, arm64_sequoia: "ac1712cc21fdf235ffe82b69278fe633f3b90d3e61d641c75682b33f815ace89"
    sha256 cellar: :any,                 arm64_linux:   "89ebc84fa2609fbb9b51d133d15393e4ffa877f963b3eec5eab36ed1809fab99"
    sha256 cellar: :any,                 x86_64_linux:  "feee66fc4f50cef4a47eaaf9be06245fcf939b0177d2ba39e7c7b6085d0fb4f0"
  end

  depends_on "rust" => :build
  uses_from_macos "git"

  def install
    ENV["GHIST_BUILD_VERSION"] = "#{version} (471b3d926975046b345864f3d788ebc075db3270)"
    system "cargo", "install", *std_cargo_args
    generate_completions_from_executable(bin/"ghist", "--completions", shells: [:bash, :zsh])
  end

  test do
    assert_equal "#{version} (471b3d926975046b345864f3d788ebc075db3270)", shell_output("#{bin}/ghist --version").strip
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

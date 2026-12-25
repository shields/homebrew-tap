# Copyright © 2026 Michael Shields
# SPDX-License-Identifier: Apache-2.0

class Freshl < Formula
  desc "Modern ls replacement with git awareness"
  homepage "https://msrl.dev/freshl"
  url "https://github.com/shields/freshl/archive/refs/tags/v0.20261225.1.tar.gz"
  sha256 "505c3bb74eb6ca761c440cdb48dfa0ae807377fa35a888df87f9388232568bed"
  license "Apache-2.0"

  bottle do
    root_url "https://github.com/shields/homebrew-tap/releases/download/freshl-0.20261225.1"
    sha256 cellar: :any_skip_relocation, arm64_sequoia: "f6cde0bb87af69eb03a2d460c4830bfc60b3fc777840a2d7752447137b6378f4"
    sha256 cellar: :any,                 arm64_linux:   "d7173aaeb01ae80cbc445d33bf4432139c501233ecbbe1a05169f8387ab529d3"
    sha256 cellar: :any,                 x86_64_linux:  "354cd556aa23310736a826f6a8fde7454b694005b3154f9aa4c9e4bbf40c7c32"
  end

  depends_on "rust" => :build

  def install
    ENV["FRESHL_BUILD_VERSION"] = "#{version} (6348bf1f97e5ced3f2120b3fa8097174b71302ca)"
    system "cargo", "install", *std_cargo_args
  end

  test do
    assert_equal "#{version} (6348bf1f97e5ced3f2120b3fa8097174b71302ca)", shell_output("#{bin}/freshl --version").strip

    system "git", "init", "--quiet"
    (testpath/"a.txt").write "hello"
    assert_match(/\?\s+a\.txt/, shell_output(bin/"freshl"))
  end
end

# Copyright © 2026 Michael Shields
# SPDX-License-Identifier: Apache-2.0

class Freshl < Formula
  desc "Modern ls replacement with git awareness"
  homepage "https://msrl.dev/freshl"
  url "https://github.com/shields/freshl/archive/refs/tags/v0.20261225.1.tar.gz"
  sha256 "505c3bb74eb6ca761c440cdb48dfa0ae807377fa35a888df87f9388232568bed"
  license "Apache-2.0"

  bottle do
    root_url "https://github.com/shields/homebrew-tap/releases/download/freshl-0.20261224.1"
    sha256 cellar: :any_skip_relocation, arm64_sequoia: "c055eca284e9c0116d3d90feec46676011258ee9624436fdec57a07e2ded94c0"
    sha256 cellar: :any,                 arm64_linux:   "4b99c979fe181f6fe2a5c05e6a636bf39681631597a0f9fea810b1209a7e57e4"
    sha256 cellar: :any,                 x86_64_linux:  "02b8d98478ccfee16195791a7ef736d90c0e1a7af94b1d6fdf9e405e6ec8abf2"
  end

  depends_on "rust" => :build

  def install
    ENV["FRESHL_BUILD_VERSION"] = "#{version} (0e84af329a7570bdcf7e77b3d165146ba920b935)"
    system "cargo", "install", *std_cargo_args
  end

  test do
    assert_equal "#{version} (0e84af329a7570bdcf7e77b3d165146ba920b935)", shell_output("#{bin}/freshl --version").strip

    system "git", "init", "--quiet"
    (testpath/"a.txt").write "hello"
    assert_match(/\?\s+a\.txt/, shell_output(bin/"freshl"))
  end
end

# Copyright © 2026 Michael Shields
# SPDX-License-Identifier: Apache-2.0

class Freshl < Formula
  desc "Modern ls replacement with git awareness"
  homepage "https://msrl.dev/freshl"
  url "https://github.com/shields/freshl/archive/refs/tags/v0.20261218.1.tar.gz"
  sha256 "4958e28d70c35340f92f909bc62908f5292e6bcc088f2b4841acc1e0e564dbdc"
  license "Apache-2.0"

  bottle do
    root_url "https://github.com/shields/homebrew-tap/releases/download/freshl-0.20261218.1"
    sha256 cellar: :any_skip_relocation, arm64_sequoia: "8d5b38cc1c9745e5cc7b7001838521f9168fae5d9970201ac3dff36a379bbfa1"
    sha256 cellar: :any,                 arm64_linux:   "c03496ad6c2f4facb7115851c6f0522897655f6bf2ab454e9410a2abce22db8d"
    sha256 cellar: :any,                 x86_64_linux:  "cfaf609d20064bee8d08a677944698fe386dded0f5d2109683f77faf5f39e3eb"
  end

  depends_on "rust" => :build

  def install
    ENV["FRESHL_BUILD_VERSION"] = "#{version} (bf03e23ec54367d458bc6babcb92ab6e80752e1b)"
    system "cargo", "install", *std_cargo_args
  end

  test do
    assert_equal "#{version} (bf03e23ec54367d458bc6babcb92ab6e80752e1b)", shell_output("#{bin}/freshl --version").strip

    system "git", "init", "--quiet"
    (testpath/"a.txt").write "hello"
    assert_match(/\?\s+a\.txt/, shell_output(bin/"freshl"))
  end
end

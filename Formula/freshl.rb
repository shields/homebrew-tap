# Copyright © 2026 Michael Shields
# SPDX-License-Identifier: Apache-2.0

class Freshl < Formula
  desc "Modern ls replacement with git awareness"
  homepage "https://msrl.dev/freshl"
  url "https://github.com/shields/freshl/archive/refs/tags/v0.20270101.1.tar.gz"
  sha256 "2a6a84ca0ce09634518fee77c997afa26cfb1b777212215deca92045c5f13ba9"
  license "Apache-2.0"

  bottle do
    root_url "https://github.com/shields/homebrew-tap/releases/download/freshl-0.20270101.1"
    sha256 cellar: :any_skip_relocation, arm64_sequoia: "c9e0ca3fee286b28225e8b67d76d4f9d0ecf3c1cd2ab2cc5daf9bde2892f7232"
    sha256 cellar: :any,                 arm64_linux:   "bc0299f59cb8e54bfec0b9a08d34aa4ed688120e9cb319a28ebcc746ec3b2e90"
    sha256 cellar: :any,                 x86_64_linux:  "004d9902d8dba83007be5fbe9f12e3d15918bd83935f808d6592b3ac2e3697ae"
  end

  depends_on "rust" => :build

  def install
    ENV["FRESHL_BUILD_VERSION"] = "#{version} (b9d12a67d884525a3fecac4329b88b36768d704e)"
    system "cargo", "install", *std_cargo_args
  end

  test do
    assert_equal "#{version} (b9d12a67d884525a3fecac4329b88b36768d704e)", shell_output("#{bin}/freshl --version").strip

    system "git", "init", "--quiet"
    (testpath/"a.txt").write "hello"
    assert_match(/\?\s+a\.txt/, shell_output(bin/"freshl"))
  end
end
